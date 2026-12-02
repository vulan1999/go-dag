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
		"sqlite3":  "INSERT INTO users (id, full_name, email) VALUES (?, ?, ?)",
		"":         "INSERT INTO users (id, full_name, email) VALUES (?, ?, ?)",
		"postgres": "INSERT INTO users (id, full_name, email) VALUES ($1, $2, $3)",
	}
	for driver, want := range tests {
		if got := insertStatement(driver, "users", cols); got != want {
			t.Errorf("driver %q: got %q, want %q", driver, got, want)
		}
	}
}

// TestPostgres_Integration runs a db_source -> db_sink round trip against a
// real PostgreSQL. It is skipped unless GODAG_TEST_POSTGRES_URL is set, e.g.
// postgres://user:pass@localhost:5432/dbname
func TestPostgres_Integration(t *testing.T) {
	raw := os.Getenv("GODAG_TEST_POSTGRES_URL")
	if raw == "" {
		t.Skip("set GODAG_TEST_POSTGRES_URL to run against a real PostgreSQL")
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("invalid GODAG_TEST_POSTGRES_URL: %v", err)
	}
	port, _ := strconv.Atoi(u.Port())
	if port == 0 {
		port = 5432
	}
	pass, _ := u.User.Password()
	conn := connection.Connection{
		ID: "pg", Name: "pg", Driver: "postgres",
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
		"CREATE TABLE " + src + " (id INTEGER, name TEXT)",
		"CREATE TABLE " + dst + " (id INTEGER, full_name TEXT)",
		"INSERT INTO " + src + " (id, name) VALUES (1, 'Ada'), (2, 'Linus')",
	} {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("setup %q: %v", stmt, err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(ctx, "DROP TABLE IF EXISTS "+src)
		_, _ = db.ExecContext(ctx, "DROP TABLE IF EXISTS "+dst)
	})

	cols, err := IntrospectQueryColumns(ctx, conn, "SELECT * FROM "+src)
	if err != nil || strings.Join(cols, ",") != "id,name" {
		t.Fatalf("introspect: cols=%v err=%v", cols, err)
	}

	reg := NewDefaultRegistry(WithConnectionResolver(func(string) (connection.Connection, error) { return conn, nil }))
	source, err := reg.Create("db_source", json.RawMessage(`{"connection_id":"pg","query":"SELECT id, name AS full_name FROM `+src+` ORDER BY id"}`))
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	records, err := source.Execute(ctx, nil)
	if err != nil || len(records) != 2 {
		t.Fatalf("source execute: records=%v err=%v", records, err)
	}

	sink, err := reg.Create("db_sink", json.RawMessage(`{"connection_id":"pg","table":"`+dst+`","columns":["id","full_name"]}`))
	if err != nil {
		t.Fatalf("create sink: %v", err)
	}
	if _, err := sink.Execute(ctx, records); err != nil {
		t.Fatalf("sink execute: %v", err)
	}

	var got string
	if err := db.QueryRowContext(ctx, "SELECT string_agg(full_name, ',' ORDER BY id) FROM "+dst).Scan(&got); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if got != "Ada,Linus" {
		t.Errorf("expected Ada,Linus in sink table, got %q", got)
	}
}
