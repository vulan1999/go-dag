package components

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

var testDrivers = []DriverOption{
	{Name: "sqlite3", Label: "SQLite3"},
	{Name: "postgres", Label: "PostgreSQL"},
}

func TestDriverSelect_Render(t *testing.T) {
	var buf bytes.Buffer
	if err := DriverSelect(testDrivers, "postgres").Render(context.Background(), &buf); err != nil {
		t.Fatalf("render: %v", err)
	}
	html := buf.String()
	for _, want := range []string{
		`<select id="conn-driver" name="driver"`,
		`hx-get="/connections/fields"`,
		`hx-target="#conn-fields"`,
		`hx-include="closest form"`,
		`<option value="sqlite3">SQLite3</option>`,
		`<option value="postgres" selected>PostgreSQL</option>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("expected %q, got: %s", want, html)
		}
	}
}

func TestConnectionFields_Render(t *testing.T) {
	render := func(t *testing.T, vals ConnectionFormValues) string {
		t.Helper()
		var buf bytes.Buffer
		if err := ConnectionFields(vals).Render(context.Background(), &buf); err != nil {
			t.Fatalf("render: %v", err)
		}
		return buf.String()
	}

	for _, driver := range []string{"sqlite3", ""} {
		html := render(t, ConnectionFormValues{Driver: driver, DSN: "a.sqlite"})
		if !strings.Contains(html, `name="dsn"`) || !strings.Contains(html, `value="a.sqlite"`) {
			t.Errorf("driver %q: expected DSN input with typed value, got: %s", driver, html)
		}
		if strings.Contains(html, `name="host"`) {
			t.Errorf("driver %q: unexpected network fields", driver)
		}
	}

	html := render(t, ConnectionFormValues{Driver: "postgres", Host: "db.local", Port: "5432", Username: "etl", Password: "secret", Database: "dw", NetworkFields: true})
	for _, want := range []string{
		`name="host" value="db.local"`,
		`type="number" name="port" value="5432"`,
		`name="username" value="etl"`,
		`type="password" name="password" value="secret" autocomplete="new-password"`,
		`name="database" value="dw"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("postgres: expected %q, got: %s", want, html)
		}
	}
	if strings.Contains(html, `name="dsn"`) {
		t.Errorf("postgres must not show the DSN input")
	}
	if !strings.Contains(html, ">Database</label>") || strings.Contains(html, "Service name") {
		t.Errorf("postgres: expected the Database label, got: %s", html)
	}

	html = render(t, ConnectionFormValues{Driver: "oracle", Database: "ORCLPDB1", NetworkFields: true})
	if !strings.Contains(html, ">Service name</label>") || !strings.Contains(html, `name="database" value="ORCLPDB1"`) {
		t.Errorf("oracle: expected the Service name label on the database input, got: %s", html)
	}
}

func TestConnectionFormCard_Render(t *testing.T) {
	t.Run("add", func(t *testing.T) {
		var buf bytes.Buffer
		if err := ConnectionFormCard(testDrivers, ConnectionFormValues{Driver: "sqlite3"}, "").Render(context.Background(), &buf); err != nil {
			t.Fatalf("render: %v", err)
		}
		html := buf.String()
		for _, want := range []string{`id="connection-form-card"`, "Add Connection", `hx-post="/connections"`, `hx-target="#connections-workspace"`, `name="name"`, `id="conn-fields"`, "Cancel"} {
			if !strings.Contains(html, want) {
				t.Errorf("expected %q, got: %s", want, html)
			}
		}
		if strings.Contains(html, "hx-put") || strings.Contains(html, `role="alert"`) {
			t.Errorf("unexpected hx-put or error on an empty add form: %s", html)
		}
	})

	t.Run("edit with error", func(t *testing.T) {
		var buf bytes.Buffer
		vals := ConnectionFormValues{ID: "c-1", Name: "Main", Driver: "sqlite3", DSN: "a.sqlite"}
		if err := ConnectionFormCard(testDrivers, vals, "boom").Render(context.Background(), &buf); err != nil {
			t.Fatalf("render: %v", err)
		}
		html := buf.String()
		for _, want := range []string{"Edit Connection", `hx-put="/connections/c-1"`, `value="Main"`, `value="a.sqlite"`, `role="alert"`, "boom", "Save Changes"} {
			if !strings.Contains(html, want) {
				t.Errorf("expected %q, got: %s", want, html)
			}
		}
		if strings.Contains(html, "hx-post") {
			t.Errorf("edit form must not post a new connection")
		}
	})
}

func TestConnectionsWorkspace_Render(t *testing.T) {
	t.Run("empty", func(t *testing.T) {
		var buf bytes.Buffer
		if err := ConnectionsWorkspace(nil, "", nil).Render(context.Background(), &buf); err != nil {
			t.Fatalf("render: %v", err)
		}
		html := buf.String()
		for _, want := range []string{`id="connections-workspace"`, `id="add-connection-btn"`, `hx-get="/connections/new"`, "No connections yet", `id="connection-panel"`} {
			if !strings.Contains(html, want) {
				t.Errorf("expected %q, got: %s", want, html)
			}
		}
	})

	t.Run("list with error and open panel", func(t *testing.T) {
		var buf bytes.Buffer
		conns := []ConnectionView{{ID: "c-1", Name: "Main", DriverLabel: "SQLite3", Target: "a.sqlite"}}
		panel := ConnectionFormCard(testDrivers, ConnectionFormValues{Driver: "sqlite3"}, "")
		if err := ConnectionsWorkspace(conns, "in use", panel).Render(context.Background(), &buf); err != nil {
			t.Fatalf("render: %v", err)
		}
		html := buf.String()
		for _, want := range []string{`data-connection-id="c-1"`, "Main", "SQLite3", "a.sqlite", `hx-get="/connections/c-1"`, `hx-delete="/connections/c-1"`, `role="alert"`, "in use", `id="connection-form-card"`} {
			if !strings.Contains(html, want) {
				t.Errorf("expected %q, got: %s", want, html)
			}
		}
	})
}
