package connection

import (
	"errors"
	"net/url"
	"strings"
	"testing"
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
