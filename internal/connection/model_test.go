package connection

import (
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
	"github.com/microsoft/go-mssqldb/msdsn"
	oracleconfig "github.com/sijms/go-ora/v2/configurations"
)

func TestSupportedDrivers(t *testing.T) {
	want := map[string]string{
		"sqlite3":   "SQLite3",
		"postgres":  "PostgreSQL",
		"sqlserver": "Microsoft SQL Server",
		"mysql":     "MySQL",
		"oracle":    "Oracle",
	}
	if len(SupportedDrivers) != len(want) {
		t.Fatalf("expected %d drivers, got %d", len(want), len(SupportedDrivers))
	}
	for _, d := range SupportedDrivers {
		if want[d.Name] != d.Label {
			t.Errorf("driver %q: expected label %q, got %q", d.Name, want[d.Name], d.Label)
		}
		if !IsSupportedDriver(d.Name) {
			t.Errorf("IsSupportedDriver(%q) = false", d.Name)
		}
		if DriverLabel(d.Name) != d.Label {
			t.Errorf("DriverLabel(%q) = %q", d.Name, DriverLabel(d.Name))
		}
	}
	if IsSupportedDriver("") || IsSupportedDriver("SQLITE3") || IsSupportedDriver("bogus") {
		t.Errorf("expected empty, wrong-case and unknown names to be unsupported")
	}
	if DriverLabel("bogus") != "bogus" {
		t.Errorf("expected unknown driver label to fall back to its name")
	}
}

func TestConnection_Normalize(t *testing.T) {
	t.Run("sqlite keeps only the DSN", func(t *testing.T) {
		c := Connection{Name: "  Main  ", DSN: " a.sqlite ", Host: "h", Port: 5432, Username: "u", Password: "p", Database: "d"}
		c.Normalize()
		want := Connection{Name: "Main", Driver: DefaultDriver, DSN: "a.sqlite"}
		if c != want {
			t.Errorf("expected %+v, got %+v", want, c)
		}
	})

	t.Run("postgres keeps network fields and drops the DSN", func(t *testing.T) {
		c := Connection{Driver: " postgres ", DSN: "a.sqlite", Host: " db.local ", Port: 5432, Username: " etl ", Password: " p w ", Database: " dw "}
		c.Normalize()
		want := Connection{Driver: "postgres", Host: "db.local", Port: 5432, Username: "etl", Password: " p w ", Database: "dw"}
		if c != want {
			t.Errorf("expected %+v, got %+v", want, c)
		}
	})
}

func TestConnection_Validate(t *testing.T) {
	tests := []struct {
		name    string
		conn    Connection
		saved   bool
		wantErr bool
	}{
		{"inline sqlite with dsn", Connection{Driver: "sqlite3", DSN: "a.sqlite"}, false, false},
		{"empty driver defaults to sqlite3", Connection{DSN: "a.sqlite"}, false, false},
		{"missing dsn", Connection{Driver: "sqlite3"}, false, true},
		{"unsupported driver", Connection{Driver: "bogus", DSN: "x"}, false, true},
		{"saved without name", Connection{Driver: "sqlite3", DSN: "a.sqlite"}, true, true},
		{"saved with name", Connection{Name: "Main", Driver: "sqlite3", DSN: "a.sqlite"}, true, false},
		{"postgres complete", Connection{Driver: "postgres", Host: "h", Port: 5432, Username: "u", Database: "d"}, false, false},
		{"postgres without password is allowed", Connection{Driver: "postgres", Host: "h", Port: 5432, Username: "u", Database: "d"}, false, false},
		{"postgres does not need a DSN", Connection{Driver: "postgres", Host: "h", Port: 1, Username: "u", Database: "d", DSN: ""}, false, false},
		{"postgres missing host", Connection{Driver: "postgres", Port: 5432, Username: "u", Database: "d"}, false, true},
		{"postgres missing port", Connection{Driver: "postgres", Host: "h", Username: "u", Database: "d"}, false, true},
		{"postgres port too high", Connection{Driver: "postgres", Host: "h", Port: 70000, Username: "u", Database: "d"}, false, true},
		{"postgres missing username", Connection{Driver: "postgres", Host: "h", Port: 5432, Database: "d"}, false, true},
		{"postgres missing database", Connection{Driver: "postgres", Host: "h", Port: 5432, Username: "u"}, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.conn.Validate()
			if tt.saved {
				err = tt.conn.ValidateSaved()
			}
			if tt.wantErr && !errors.Is(err, ErrInvalid) {
				t.Errorf("expected ErrInvalid, got %v", err)
			}
			if !tt.wantErr && err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}

func TestConnection_DriverAndDSN(t *testing.T) {
	c := Connection{DSN: " a.sqlite "}
	if c.SQLDriverName() != "sqlite3" {
		t.Errorf("expected default sql driver name, got %q", c.SQLDriverName())
	}
	if c.DataSourceName() != "a.sqlite" || c.Target() != "a.sqlite" {
		t.Errorf("unexpected dsn/target: %q / %q", c.DataSourceName(), c.Target())
	}
}

func TestConnection_Open(t *testing.T) {
	if _, err := (Connection{Driver: "sqlite3"}).Open(); !errors.Is(err, ErrInvalid) {
		t.Errorf("expected ErrInvalid when opening an invalid connection, got %v", err)
	}
	db, err := (Connection{Driver: "sqlite3", DSN: ":memory:"}).Open()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		t.Errorf("expected in-memory sqlite to ping, got %v", err)
	}
}

func TestPostgres_DataSourceName(t *testing.T) {
	tests := []struct {
		name string
		conn Connection
		want string
	}{
		{
			"plain",
			Connection{Driver: "postgres", Host: "db.local", Port: 5432, Username: "etl", Password: "secret", Database: "dw"},
			"postgres://etl:secret@db.local:5432/dw",
		},
		{
			"no password",
			Connection{Driver: "postgres", Host: "db.local", Port: 6543, Username: "etl", Database: "dw"},
			"postgres://etl@db.local:6543/dw",
		},
		{
			"special characters are escaped",
			Connection{Driver: "postgres", Host: "db.local", Port: 5432, Username: "us@er:x", Password: "p@ss:w/rd?#%", Database: "my db/x"},
			"postgres://us%40er%3Ax:p%40ss%3Aw%2Frd%3F%23%25@db.local:5432/my%20db%2Fx",
		},
		{
			"ipv6 host",
			Connection{Driver: "postgres", Host: "::1", Port: 5432, Username: "etl", Database: "dw"},
			"postgres://etl@[::1]:5432/dw",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.conn.DataSourceName(); got != tt.want {
				t.Errorf("DataSourceName() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPostgres_DataSourceNameRoundTrip(t *testing.T) {
	// The escaped connection string must parse back to the exact credentials.
	c := Connection{Driver: "postgres", Host: "db.local", Port: 5432, Username: "us@er:x", Password: "p@ss:w/rd?#% ", Database: "my db/x"}
	u, err := url.Parse(c.DataSourceName())
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	pass, _ := u.User.Password()
	if u.User.Username() != c.Username || pass != c.Password || u.Hostname() != "db.local" || u.Port() != "5432" || strings.TrimPrefix(u.Path, "/") != c.Database {
		t.Errorf("round trip mismatch: user=%q pass=%q host=%q port=%q path=%q", u.User.Username(), pass, u.Hostname(), u.Port(), u.Path)
	}
}

func TestPostgres_DriverNameTargetAndPort(t *testing.T) {
	c := Connection{Driver: "postgres", Host: "db.local", Port: 5432, Username: "etl", Password: "secret", Database: "dw"}
	if c.SQLDriverName() != "pgx" {
		t.Errorf("expected pgx sql driver, got %q", c.SQLDriverName())
	}
	if c.Target() != "db.local:5432/dw" || strings.Contains(c.Target(), "secret") {
		t.Errorf("unexpected target %q", c.Target())
	}
	if !UsesNetworkFields("postgres") || UsesNetworkFields("sqlite3") {
		t.Errorf("unexpected UsesNetworkFields result")
	}
	if DefaultPort("postgres") != 5432 || DefaultPort("sqlite3") != 0 || DefaultPort("bogus") != 0 {
		t.Errorf("unexpected default ports")
	}
	// sql.Open does not connect, so this checks the pgx driver is registered.
	db, err := c.Open()
	if err != nil {
		t.Fatalf("expected pgx driver to be registered, got %v", err)
	}
	_ = db.Close()
}

// networkTestConn has characters that break naive connection strings.
func networkTestConn(driver string) Connection {
	return Connection{
		Driver: driver, Host: "db.local", Port: 4321,
		Username: "us@er:x", Password: "p@ss:w/rd?#%;& ()", Database: "my db/x?",
	}
}

func TestNetworkDrivers(t *testing.T) {
	tests := map[string]struct {
		sqlName string
		port    int
	}{
		"postgres":  {"pgx", 5432},
		"mysql":     {"mysql", 3306},
		"sqlserver": {"sqlserver", 1433},
		"oracle":    {"oracle", 1521},
	}
	for driver, want := range tests {
		t.Run(driver, func(t *testing.T) {
			if !UsesNetworkFields(driver) {
				t.Errorf("expected network fields")
			}
			if DefaultPort(driver) != want.port {
				t.Errorf("default port = %d, want %d", DefaultPort(driver), want.port)
			}
			c := networkTestConn(driver)
			if c.SQLDriverName() != want.sqlName {
				t.Errorf("sql driver = %q, want %q", c.SQLDriverName(), want.sqlName)
			}
			if c.Target() != "db.local:4321/my db/x?" || strings.Contains(c.Target(), c.Password) {
				t.Errorf("unexpected target %q", c.Target())
			}
			// Normalize drops the DSN for every network driver.
			c.DSN = "x"
			c.Normalize()
			if c.DSN != "" || c.Host != "db.local" {
				t.Errorf("unexpected normalized connection %+v", c)
			}
			// Missing fields are rejected for every network driver.
			if err := (Connection{Driver: driver, Host: "h", Port: 1, Username: "u"}).Validate(); !errors.Is(err, ErrInvalid) {
				t.Errorf("expected missing database to be rejected, got %v", err)
			}
			// sql.Open does not connect, so this checks the driver is registered.
			db, err := c.Open()
			if err != nil {
				t.Fatalf("expected %s driver to be registered, got %v", want.sqlName, err)
			}
			_ = db.Close()
		})
	}
}

func TestMySQL_DataSourceName(t *testing.T) {
	plain := Connection{Driver: "mysql", Host: "db.local", Port: 3306, Username: "etl", Password: "secret", Database: "dw"}
	if got, want := plain.DataSourceName(), "etl:secret@tcp(db.local:3306)/dw"; !strings.HasPrefix(got, want) {
		t.Errorf("DataSourceName() = %q, want prefix %q", got, want)
	}

	c := networkTestConn("mysql")
	c.Username = "us@er" // the MySQL DSN format cannot hold ':' in the username; Open passes the config directly
	cfg, err := mysql.ParseDSN(c.DataSourceName())
	if err != nil {
		t.Fatalf("parse %q: %v", c.DataSourceName(), err)
	}
	if cfg.User != c.Username || cfg.Passwd != c.Password || cfg.Addr != "db.local:4321" || cfg.Net != "tcp" || cfg.DBName != c.Database {
		t.Errorf("round trip mismatch: %+v", cfg)
	}

	cfg = networkTestConn("mysql").mysqlConfig()
	if cfg.User != "us@er:x" || cfg.Passwd != "p@ss:w/rd?#%;& ()" || cfg.DBName != "my db/x?" {
		t.Errorf("unexpected mysql config %+v", cfg)
	}

	ipv6 := Connection{Driver: "mysql", Host: "::1", Port: 3306, Username: "etl", Database: "dw"}
	if cfg, err := mysql.ParseDSN(ipv6.DataSourceName()); err != nil || cfg.Addr != "[::1]:3306" {
		t.Errorf("ipv6: cfg=%+v err=%v", cfg, err)
	}
}

func TestSQLServer_DataSourceName(t *testing.T) {
	plain := Connection{Driver: "sqlserver", Host: "db.local", Port: 1433, Username: "etl", Password: "secret", Database: "dw"}
	if got, want := plain.DataSourceName(), "sqlserver://etl:secret@db.local:1433?database=dw"; got != want {
		t.Errorf("DataSourceName() = %q, want %q", got, want)
	}

	c := networkTestConn("sqlserver")
	cfg, err := msdsn.Parse(c.DataSourceName())
	if err != nil {
		t.Fatalf("parse %q: %v", c.DataSourceName(), err)
	}
	if cfg.User != c.Username || cfg.Password != c.Password || cfg.Host != "db.local" || cfg.Port != 4321 || cfg.Database != c.Database {
		t.Errorf("round trip mismatch: user=%q pass=%q host=%q port=%d db=%q", cfg.User, cfg.Password, cfg.Host, cfg.Port, cfg.Database)
	}
}

func TestOracle_DataSourceName(t *testing.T) {
	plain := Connection{Driver: "oracle", Host: "db.local", Port: 1521, Username: "etl", Password: "secret", Database: "ORCLPDB1"}
	if got, want := plain.DataSourceName(), "oracle://etl:secret@db.local:1521/ORCLPDB1"; got != want {
		t.Errorf("DataSourceName() = %q, want %q", got, want)
	}

	c := networkTestConn("oracle")
	c.Database = "my service?#" // Oracle trims slashes around the service name.
	cfg, err := oracleconfig.ParseConfig(c.DataSourceName())
	if err != nil {
		t.Fatalf("parse %q: %v", c.DataSourceName(), err)
	}
	if cfg.UserID != c.Username || cfg.Password != c.Password || cfg.ServiceName != c.Database {
		t.Errorf("round trip mismatch: user=%q pass=%q service=%q", cfg.UserID, cfg.Password, cfg.ServiceName)
	}
}
