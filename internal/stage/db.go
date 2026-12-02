package stage

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"strings"

	_ "github.com/mattn/go-sqlite3"

	"github.com/vulan1999/go-dag/internal/connection"
)

var validIdentifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// ConnectionResolver looks up a saved connection by its ID.
type ConnectionResolver func(id string) (connection.Connection, error)

// dbConnection holds the connection fields shared by db_source and db_sink
// configs. A stage references a saved connection by ConnectionID; stages saved
// before saved connections existed carry an inline Driver and DSN instead.
type dbConnection struct {
	ConnectionID string `json:"connection_id,omitempty"`
	Driver       string `json:"driver,omitempty"`
	DSN          string `json:"dsn,omitempty"`
}

// resolve returns the connection a DB stage uses.
func (c dbConnection) resolve(resolver ConnectionResolver) (connection.Connection, error) {
	if id := strings.TrimSpace(c.ConnectionID); id != "" {
		if resolver == nil {
			return connection.Connection{}, fmt.Errorf("%w: saved connections are not available", ErrInvalidConfig)
		}
		conn, err := resolver(id)
		if err != nil {
			return connection.Connection{}, fmt.Errorf("%w: unknown connection %q", ErrInvalidConfig, id)
		}
		if err := conn.Validate(); err != nil {
			return connection.Connection{}, fmt.Errorf("%w: %v", ErrInvalidConfig, err)
		}
		return conn, nil
	}

	conn := connection.Connection{Driver: c.Driver, DSN: c.DSN}
	conn.Normalize()
	if !connection.IsSupportedDriver(conn.Driver) {
		return connection.Connection{}, fmt.Errorf("%w: unsupported driver %q", ErrInvalidConfig, conn.Driver)
	}
	if conn.DSN == "" {
		return connection.Connection{}, fmt.Errorf("%w: connection is required", ErrInvalidConfig)
	}
	return conn, nil
}

// DBSourceConfig configures reading records from a SQL database.
type DBSourceConfig struct {
	ConnectionID string   `json:"connection_id,omitempty"`
	Driver       string   `json:"driver,omitempty"` // legacy inline connection
	DSN          string   `json:"dsn,omitempty"`    // legacy inline connection
	Query        string   `json:"query"`
	Columns      []string `json:"columns,omitempty"`
}

type DBSourceStage struct {
	cfg  DBSourceConfig
	conn connection.Connection
}

// NewDBSourceStage creates a db_source stage that can only use an inline
// connection. Use a registry with WithConnectionResolver for saved connections.
func NewDBSourceStage(raw json.RawMessage) (Stage, error) {
	return newDBSourceStage(raw, nil)
}

func newDBSourceStage(raw json.RawMessage, resolver ConnectionResolver) (Stage, error) {
	var cfg DBSourceConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidConfig, err)
	}
	conn, err := dbConnection{ConnectionID: cfg.ConnectionID, Driver: cfg.Driver, DSN: cfg.DSN}.resolve(resolver)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(cfg.Query) == "" {
		return nil, fmt.Errorf("%w: query is required", ErrInvalidConfig)
	}
	return &DBSourceStage{cfg: cfg, conn: conn}, nil
}

func (s *DBSourceStage) Type() string { return "db_source" }

func (s *DBSourceStage) Execute(ctx context.Context, _ []Record) ([]Record, error) {
	db, err := s.conn.Open()
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}
	defer db.Close()

	rows, err := db.QueryContext(ctx, trimQuery(s.cfg.Query))
	if err != nil {
		return nil, fmt.Errorf("failed to execute query: %w", err)
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("failed to read columns: %w", err)
	}

	out := make([]Record, 0)
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		values := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range values {
			ptrs[i] = &values[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, fmt.Errorf("failed to scan row: %w", err)
		}
		rec := make(Record, len(cols))
		for i, col := range cols {
			if b, ok := values[i].([]byte); ok {
				rec[col] = string(b)
			} else {
				rec[col] = values[i]
			}
		}
		out = append(out, rec)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("row iteration error: %w", err)
	}

	return out, nil
}

// DBSinkConfig configures writing records into a SQL table.
type DBSinkConfig struct {
	ConnectionID string   `json:"connection_id,omitempty"`
	Driver       string   `json:"driver,omitempty"` // legacy inline connection
	DSN          string   `json:"dsn,omitempty"`    // legacy inline connection
	Table        string   `json:"table"`
	Columns      []string `json:"columns"`
}

type DBSinkStage struct {
	cfg  DBSinkConfig
	conn connection.Connection
}

// NewDBSinkStage creates a db_sink stage that can only use an inline
// connection. Use a registry with WithConnectionResolver for saved connections.
func NewDBSinkStage(raw json.RawMessage) (Stage, error) {
	return newDBSinkStage(raw, nil)
}

func newDBSinkStage(raw json.RawMessage, resolver ConnectionResolver) (Stage, error) {
	var cfg DBSinkConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidConfig, err)
	}
	conn, err := dbConnection{ConnectionID: cfg.ConnectionID, Driver: cfg.Driver, DSN: cfg.DSN}.resolve(resolver)
	if err != nil {
		return nil, err
	}
	if !validIdentifier.MatchString(cfg.Table) {
		return nil, fmt.Errorf("%w: invalid table name %q", ErrInvalidConfig, cfg.Table)
	}
	if len(cfg.Columns) == 0 {
		return nil, fmt.Errorf("%w: columns are required", ErrInvalidConfig)
	}
	for _, col := range cfg.Columns {
		if !validIdentifier.MatchString(col) {
			return nil, fmt.Errorf("%w: invalid column name %q", ErrInvalidConfig, col)
		}
	}
	return &DBSinkStage{cfg: cfg, conn: conn}, nil
}

func (s *DBSinkStage) Type() string { return "db_sink" }

func (s *DBSinkStage) Execute(ctx context.Context, inputs []Record) ([]Record, error) {
	if len(inputs) == 0 {
		return []Record{}, nil
	}

	db, err := s.conn.Open()
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}
	defer db.Close()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(ctx, insertStatement(s.conn.Driver, s.cfg.Table, s.cfg.Columns))
	if err != nil {
		return nil, fmt.Errorf("failed to prepare insert statement: %w", err)
	}
	defer stmt.Close()

	out := make([]Record, 0, len(inputs))
	for _, rec := range inputs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		args := make([]any, len(s.cfg.Columns))
		for i, col := range s.cfg.Columns {
			args[i] = rec[col]
		}
		if _, err := stmt.ExecContext(ctx, args...); err != nil {
			return nil, fmt.Errorf("failed to insert record: %w", err)
		}
		out = append(out, maps.Clone(rec))
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return out, nil
}

// trimQuery drops surrounding whitespace and trailing semicolons, which some
// drivers (Oracle) reject.
func trimQuery(query string) string {
	return strings.TrimRight(strings.TrimSpace(query), "; \t\r\n")
}

// placeholder returns the bind parameter for the n-th value (1-based) in the
// style the driver expects.
func placeholder(driver string, n int) string {
	switch driver {
	case "postgres":
		return fmt.Sprintf("$%d", n)
	case "sqlserver":
		return fmt.Sprintf("@p%d", n)
	case "oracle":
		return fmt.Sprintf(":%d", n)
	default:
		return "?"
	}
}

// insertStatement builds the INSERT used by db_sink. Table and column names
// are validated identifiers, so they are safe to inline.
func insertStatement(driver, table string, columns []string) string {
	placeholders := make([]string, len(columns))
	for i := range placeholders {
		placeholders[i] = placeholder(driver, i+1)
	}
	return fmt.Sprintf(
		"INSERT INTO %s (%s) VALUES (%s)",
		table,
		strings.Join(columns, ", "),
		strings.Join(placeholders, ", "),
	)
}
