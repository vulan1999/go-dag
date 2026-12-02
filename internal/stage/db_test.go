package stage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/vulan1999/go-dag/internal/connection"
)

func TestDBSourceAndSink_ETL(t *testing.T) {
	tmpDir := t.TempDir()
	dbAPath := filepath.Join(tmpDir, "db_a.sqlite")
	dbBPath := filepath.Join(tmpDir, "db_b.sqlite")

	// Setup DB A with source data
	dbA, err := sql.Open("sqlite3", dbAPath)
	if err != nil {
		t.Fatalf("failed to open db_a: %v", err)
	}
	defer dbA.Close()

	if _, err := dbA.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT, active INTEGER);
		INSERT INTO users (id, name, active) VALUES (1, 'Alice', 1), (2, 'Bob', 0);`); err != nil {
		t.Fatalf("failed to seed db_a: %v", err)
	}

	// Setup DB B with target table
	dbB, err := sql.Open("sqlite3", dbBPath)
	if err != nil {
		t.Fatalf("failed to open db_b: %v", err)
	}
	defer dbB.Close()

	if _, err := dbB.Exec(`CREATE TABLE target_users (id INTEGER PRIMARY KEY, full_name TEXT);`); err != nil {
		t.Fatalf("failed to create target_users in db_b: %v", err)
	}

	// 1. Extract from DB A
	srcCfg := fmt.Sprintf(`{"dsn": %q, "query": "SELECT id, name, active FROM users"}`, dbAPath)
	src, err := NewDBSourceStage(json.RawMessage(srcCfg))
	if err != nil {
		t.Fatalf("failed to create db_source: %v", err)
	}

	rows, err := src.Execute(context.Background(), nil)
	if err != nil {
		t.Fatalf("db_source execute failed: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("expected 2 rows from db_a, got %d", len(rows))
	}

	// 2. Filter active == 1
	filter, err := NewFilterStage(json.RawMessage(`{"field":"active","op":"eq","value":1}`))
	if err != nil {
		t.Fatalf("failed to create filter: %v", err)
	}
	filtered, err := filter.Execute(context.Background(), rows)
	if err != nil {
		t.Fatalf("filter execute failed: %v", err)
	}
	if len(filtered) != 1 {
		t.Fatalf("expected 1 active row, got %d", len(filtered))
	}

	// 3. Transform name -> full_name
	transform, err := NewTransformStage(json.RawMessage(`{"rename":{"name":"full_name"}}`))
	if err != nil {
		t.Fatalf("failed to create transform: %v", err)
	}
	transformed, err := transform.Execute(context.Background(), filtered)
	if err != nil {
		t.Fatalf("transform execute failed: %v", err)
	}

	// 4. Load into DB B
	sinkCfg := fmt.Sprintf(`{"dsn": %q, "table": "target_users", "columns": ["id", "full_name"]}`, dbBPath)
	sink, err := NewDBSinkStage(json.RawMessage(sinkCfg))
	if err != nil {
		t.Fatalf("failed to create db_sink: %v", err)
	}
	if _, err := sink.Execute(context.Background(), transformed); err != nil {
		t.Fatalf("db_sink execute failed: %v", err)
	}

	// Verify DB B contents
	var gotID int
	var gotName string
	if err := dbB.QueryRow(`SELECT id, full_name FROM target_users`).Scan(&gotID, &gotName); err != nil {
		t.Fatalf("failed to query db_b: %v", err)
	}
	if gotID != 1 || gotName != "Alice" {
		t.Errorf("expected (1, Alice) in db_b, got (%d, %q)", gotID, gotName)
	}
}

func TestDBStages_ConfigValidation(t *testing.T) {
	if _, err := NewDBSourceStage(json.RawMessage(`{}`)); !errors.Is(err, ErrInvalidConfig) {
		t.Errorf("expected ErrInvalidConfig for missing dsn, got %v", err)
	}
	if _, err := NewDBSourceStage(json.RawMessage(`{"dsn":"a.db"}`)); !errors.Is(err, ErrInvalidConfig) {
		t.Errorf("expected ErrInvalidConfig for missing query, got %v", err)
	}
	if _, err := NewDBSinkStage(json.RawMessage(`{"dsn":"b.db","table":"bad-name!","columns":["id"]}`)); !errors.Is(err, ErrInvalidConfig) {
		t.Errorf("expected ErrInvalidConfig for invalid table name, got %v", err)
	}
	if _, err := NewDBSinkStage(json.RawMessage(`{"dsn":"b.db","table":"users","columns":["bad col"]}`)); !errors.Is(err, ErrInvalidConfig) {
		t.Errorf("expected ErrInvalidConfig for invalid column name, got %v", err)
	}
}

func TestDBStages_LegacyInlineConnection(t *testing.T) {
	t.Run("empty driver defaults to sqlite3", func(t *testing.T) {
		st, err := NewDBSourceStage(json.RawMessage(`{"dsn":"a.db","query":"SELECT 1"}`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got := st.(*DBSourceStage).conn.Driver; got != connection.DefaultDriver {
			t.Errorf("expected default driver %q, got %q", connection.DefaultDriver, got)
		}
	})

	t.Run("unsupported driver is rejected", func(t *testing.T) {
		if _, err := NewDBSourceStage(json.RawMessage(`{"driver":"bogus","dsn":"a.db","query":"SELECT 1"}`)); !errors.Is(err, ErrInvalidConfig) {
			t.Errorf("expected ErrInvalidConfig for unsupported source driver, got %v", err)
		}
		if _, err := NewDBSinkStage(json.RawMessage(`{"driver":"bogus","dsn":"b.db","table":"users","columns":["id"]}`)); !errors.Is(err, ErrInvalidConfig) {
			t.Errorf("expected ErrInvalidConfig for unsupported sink driver, got %v", err)
		}
	})
}

func TestDBStages_SavedConnection(t *testing.T) {
	saved := map[string]connection.Connection{
		"c-1": {ID: "c-1", Name: "Main", Driver: "sqlite3", DSN: "a.db"},
	}
	resolver := func(id string) (connection.Connection, error) {
		c, ok := saved[id]
		if !ok {
			return connection.Connection{}, connection.ErrNotFound
		}
		return c, nil
	}
	reg := NewDefaultRegistry(WithConnectionResolver(resolver))

	t.Run("resolves connection by id", func(t *testing.T) {
		st, err := reg.Create("db_source", json.RawMessage(`{"connection_id":"c-1","query":"SELECT 1"}`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got := st.(*DBSourceStage).conn; got.ID != "c-1" || got.DSN != "a.db" {
			t.Errorf("expected saved connection c-1, got %+v", got)
		}
		sink, err := reg.Create("db_sink", json.RawMessage(`{"connection_id":"c-1","table":"users","columns":["id"]}`))
		if err != nil {
			t.Fatalf("unexpected sink error: %v", err)
		}
		if got := sink.(*DBSinkStage).conn; got.ID != "c-1" {
			t.Errorf("expected sink to use saved connection c-1, got %+v", got)
		}
	})

	t.Run("saved connection wins over inline fields", func(t *testing.T) {
		st, err := reg.Create("db_source", json.RawMessage(`{"connection_id":"c-1","driver":"bogus","dsn":"x","query":"SELECT 1"}`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got := st.(*DBSourceStage).conn.DSN; got != "a.db" {
			t.Errorf("expected saved DSN a.db, got %q", got)
		}
	})

	t.Run("unknown connection is rejected", func(t *testing.T) {
		if _, err := reg.Create("db_sink", json.RawMessage(`{"connection_id":"missing","table":"users","columns":["id"]}`)); !errors.Is(err, ErrInvalidConfig) {
			t.Errorf("expected ErrInvalidConfig for unknown connection, got %v", err)
		}
	})

	t.Run("connection id without resolver is rejected", func(t *testing.T) {
		if _, err := NewDBSourceStage(json.RawMessage(`{"connection_id":"c-1","query":"SELECT 1"}`)); !errors.Is(err, ErrInvalidConfig) {
			t.Errorf("expected ErrInvalidConfig without a resolver, got %v", err)
		}
	})

	t.Run("missing connection is rejected", func(t *testing.T) {
		if _, err := reg.Create("db_source", json.RawMessage(`{"query":"SELECT 1"}`)); !errors.Is(err, ErrInvalidConfig) {
			t.Errorf("expected ErrInvalidConfig without any connection, got %v", err)
		}
	})
}

func TestInsertStatement(t *testing.T) {
	cols := []string{"id", "full_name", "email"}
	tests := map[string]string{
		"sqlite3":   "INSERT INTO users (id, full_name, email) VALUES (?, ?, ?)",
		"":          "INSERT INTO users (id, full_name, email) VALUES (?, ?, ?)",
		"postgres":  "INSERT INTO users (id, full_name, email) VALUES ($1, $2, $3)",
		"mysql":     "INSERT INTO users (id, full_name, email) VALUES (?, ?, ?)",
		"sqlserver": "INSERT INTO users (id, full_name, email) VALUES (@p1, @p2, @p3)",
		"oracle":    "INSERT INTO users (id, full_name, email) VALUES (:1, :2, :3)",
	}
	for driver, want := range tests {
		if got := insertStatement(driver, "users", cols); got != want {
			t.Errorf("driver %q: got %q, want %q", driver, got, want)
		}
	}
}

func TestEmptyResultQuery(t *testing.T) {
	q := "SELECT id FROM users"
	tests := map[string]string{
		"sqlite3":   "SELECT * FROM (SELECT id FROM users) AS q LIMIT 0",
		"postgres":  "SELECT * FROM (SELECT id FROM users) AS q LIMIT 0",
		"mysql":     "SELECT * FROM (SELECT id FROM users) AS q LIMIT 0",
		"sqlserver": "SELECT TOP 0 * FROM (SELECT id FROM users) AS q",
		"oracle":    "SELECT * FROM (SELECT id FROM users) q WHERE 1 = 0",
	}
	for driver, want := range tests {
		if got := emptyResultQuery(driver, q); got != want {
			t.Errorf("driver %q: got %q, want %q", driver, got, want)
		}
	}
}

func TestTrimQuery(t *testing.T) {
	for in, want := range map[string]string{
		"SELECT 1":            "SELECT 1",
		"  SELECT 1 ;\n":      "SELECT 1",
		"SELECT 1;;":          "SELECT 1",
		"SELECT ';' AS x;\t ": "SELECT ';' AS x",
	} {
		if got := trimQuery(in); got != want {
			t.Errorf("trimQuery(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDBSource_TrailingSemicolon(t *testing.T) {
	conn := connection.Connection{Driver: "sqlite3", DSN: "file:semicolon?mode=memory&cache=shared"}
	db, err := conn.Open()
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	if _, err := db.Exec("CREATE TABLE t (id INTEGER); INSERT INTO t VALUES (1)"); err != nil {
		t.Fatalf("setup: %v", err)
	}
	src, err := NewDBSourceStage(json.RawMessage(`{"driver":"sqlite3","dsn":"file:semicolon?mode=memory&cache=shared","query":"SELECT id FROM t;  "}`))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	records, err := src.Execute(context.Background(), nil)
	if err != nil || len(records) != 1 {
		t.Errorf("expected one record, got %v (err %v)", records, err)
	}
}

// Integration tests run a db_source -> db_sink round trip plus column
// detection against a real database. Each is skipped unless its environment
// variable holds scheme://user:pass@host:port/database (for Oracle the path is
// the service name), e.g. GODAG_TEST_MYSQL_URL=mysql://root:pw@localhost:3306/test.

func TestPostgres_Integration(t *testing.T) {
	runIntegration(t, "postgres", "GODAG_TEST_POSTGRES_URL")
}

func TestMySQL_Integration(t *testing.T) {
	runIntegration(t, "mysql", "GODAG_TEST_MYSQL_URL")
}

func TestSQLServer_Integration(t *testing.T) {
	runIntegration(t, "sqlserver", "GODAG_TEST_SQLSERVER_URL")
}

func TestOracle_Integration(t *testing.T) {
	runIntegration(t, "oracle", "GODAG_TEST_ORACLE_URL")
}

func runIntegration(t *testing.T, driver, envVar string) {
	t.Helper()
	raw := os.Getenv(envVar)
	if raw == "" {
		t.Skipf("set %s to run against a real %s", envVar, connection.DriverLabel(driver))
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("invalid %s: %v", envVar, err)
	}
	port, _ := strconv.Atoi(u.Port())
	if port == 0 {
		port = connection.DefaultPort(driver)
	}
	pass, _ := u.User.Password()
	conn := connection.Connection{
		ID: "it", Name: "it", Driver: driver,
		Host: u.Hostname(), Port: port, Username: u.User.Username(), Password: pass,
		Database: strings.TrimPrefix(u.Path, "/"),
	}
	ctx := context.Background()

	db, err := conn.Open()
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	suffix := strconv.FormatInt(time.Now().UnixNano(), 36)
	src, dst := "godag_src_"+suffix, "godag_dst_"+suffix
	for _, stmt := range []string{
		"CREATE TABLE " + src + " (id INTEGER, name VARCHAR(100))",
		"CREATE TABLE " + dst + " (id INTEGER, full_name VARCHAR(100))",
		"INSERT INTO " + src + " (id, name) VALUES (1, 'Ada')",
		"INSERT INTO " + src + " (id, name) VALUES (2, 'Linus')",
	} {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("setup %q: %v", stmt, err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(ctx, "DROP TABLE "+src)
		_, _ = db.ExecContext(ctx, "DROP TABLE "+dst)
	})

	// Oracle returns unquoted column names in upper case.
	idCol, nameCol, fullNameCol := "id", "name", "full_name"
	if driver == "oracle" {
		idCol, nameCol, fullNameCol = "ID", "NAME", "FULL_NAME"
	}

	cols, err := IntrospectQueryColumns(ctx, conn, "SELECT * FROM "+src+";")
	if err != nil || strings.Join(cols, ",") != idCol+","+nameCol {
		t.Fatalf("introspect: cols=%v err=%v", cols, err)
	}

	reg := NewDefaultRegistry(WithConnectionResolver(func(string) (connection.Connection, error) { return conn, nil }))
	source, err := reg.Create("db_source", json.RawMessage(`{"connection_id":"it","query":"SELECT id, name AS full_name FROM `+src+` ORDER BY id;"}`))
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	records, err := source.Execute(ctx, nil)
	if err != nil || len(records) != 2 {
		t.Fatalf("source execute: records=%v err=%v", records, err)
	}

	sink, err := reg.Create("db_sink", json.RawMessage(`{"connection_id":"it","table":"`+dst+`","columns":["`+idCol+`","`+fullNameCol+`"]}`))
	if err != nil {
		t.Fatalf("create sink: %v", err)
	}
	if _, err := sink.Execute(ctx, records); err != nil {
		t.Fatalf("sink execute: %v", err)
	}

	rows, err := db.QueryContext(ctx, "SELECT full_name FROM "+dst+" ORDER BY id")
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("verify scan: %v", err)
		}
		got = append(got, name)
	}
	if strings.Join(got, ",") != "Ada,Linus" {
		t.Errorf("expected Ada,Linus in sink table, got %v", got)
	}
}
