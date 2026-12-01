package connection

import (
	"errors"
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
	c := Connection{Name: "  Main  ", DSN: " a.sqlite ", Host: " h ", Username: " u ", Database: " d "}
	c.Normalize()
	if c.Name != "Main" || c.Driver != DefaultDriver || c.DSN != "a.sqlite" || c.Host != "h" || c.Username != "u" || c.Database != "d" {
		t.Errorf("unexpected normalized connection: %+v", c)
	}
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
