package components

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestStageConfigFields_Render(t *testing.T) {
	t.Run("db_source", func(t *testing.T) {
		var buf bytes.Buffer
		if err := StageConfigFields("db_source", nil).Render(context.Background(), &buf); err != nil {
			t.Fatalf("failed to render db_source fields: %v", err)
		}
		html := buf.String()
		for _, want := range []string{`name="connection_id"`, `name="query"`, `name="columns"`} {
			if !strings.Contains(html, want) {
				t.Errorf("expected HTML to contain %q", want)
			}
		}
	})

	t.Run("transform", func(t *testing.T) {
		var buf bytes.Buffer
		if err := StageConfigFields("transform", []string{"id", "name"}).Render(context.Background(), &buf); err != nil {
			t.Fatalf("failed to render transform fields: %v", err)
		}
		html := buf.String()
		for _, want := range []string{`name="rename_from[]"`, `name="rename_to[]"`, `value="id"`, `value="name"`, "+ Add Mapping", "+ Add Static Field"} {
			if !strings.Contains(html, want) {
				t.Errorf("expected HTML to contain %q", want)
			}
		}
	})

	t.Run("db_sink with transformed columns", func(t *testing.T) {
		var buf bytes.Buffer
		if err := StageConfigFields("db_sink", []string{"id", "full_name"}).Render(context.Background(), &buf); err != nil {
			t.Fatalf("failed to render db_sink fields: %v", err)
		}
		html := buf.String()
		for _, want := range []string{`name="table"`, `name="columns"`, "Transformed Columns:", "id, full_name"} {
			if !strings.Contains(html, want) {
				t.Errorf("expected HTML to contain %q", want)
			}
		}
	})

	t.Run("NodeEditCard prefilled", func(t *testing.T) {
		var buf bytes.Buffer
		vals := StageConfigValues{
			Driver:  "sqlite3",
			DSN:     "db_a.sqlite",
			Query:   "SELECT id, name FROM users",
			Columns: "id, name",
		}
		if err := NodeEditCard("p-1", "src_a", "db_source", vals, nil, "").Render(context.Background(), &buf); err != nil {
			t.Fatalf("failed to render NodeEditCard: %v", err)
		}
		html := buf.String()
		for _, want := range []string{`hx-put="/pipelines/p-1/nodes/src_a"`, `data-selected-node="src_a"`, "closeNodeInspector", "db_a.sqlite", "SELECT id, name FROM users", "id, name"} {
			if !strings.Contains(html, want) {
				t.Errorf("expected HTML to contain %q", want)
			}
		}
	})

	t.Run("NodeAddCard empty", func(t *testing.T) {
		var buf bytes.Buffer
		if err := NodeAddCard("p-1", "", "db_source", StageConfigValues{}, nil, "").Render(context.Background(), &buf); err != nil {
			t.Fatalf("failed to render NodeAddCard: %v", err)
		}
		html := buf.String()
		for _, want := range []string{
			`id="node-add-card"`,
			`hx-post="/pipelines/p-1/nodes"`,
			`hx-target="#dag-workspace"`,
			`hx-get="/pipelines/p-1/stages/config-fields"`,
			`id="stage-config-fields"`,
			`<option value="db_source" selected>`,
			"Cancel",
			"closeNodeInspector",
		} {
			if !strings.Contains(html, want) {
				t.Errorf("expected HTML to contain %q", want)
			}
		}
		if strings.Contains(html, `role="alert"`) {
			t.Errorf("expected no error message on an empty Add Stage form")
		}
		if strings.Contains(html, "data-selected-node") {
			t.Errorf("expected Add Stage form not to mark a stage as selected")
		}
	})

	t.Run("NodeAddCard with error keeps values", func(t *testing.T) {
		var buf bytes.Buffer
		vals := StageConfigValues{Driver: "sqlite3", DSN: "db_b.sqlite", Table: "users_out", Columns: "id"}
		if err := NodeAddCard("p-1", "load", "db_sink", vals, nil, "boom").Render(context.Background(), &buf); err != nil {
			t.Fatalf("failed to render NodeAddCard: %v", err)
		}
		html := buf.String()
		for _, want := range []string{`role="alert"`, "boom", `value="load"`, `<option value="db_sink" selected>`, "db_b.sqlite", "users_out"} {
			if !strings.Contains(html, want) {
				t.Errorf("expected HTML to contain %q", want)
			}
		}
	})
}

func TestConnectionSelect_Render(t *testing.T) {
	render := func(t *testing.T, vals StageConfigValues) string {
		t.Helper()
		var buf bytes.Buffer
		if err := ConnectionSelect(vals).Render(context.Background(), &buf); err != nil {
			t.Fatalf("failed to render connection select: %v", err)
		}
		return buf.String()
	}
	opts := []ConnectionOption{
		{ID: "c-1", Name: "Main", DriverLabel: "SQLite3"},
		{ID: "c-2", Name: "Warehouse", DriverLabel: "PostgreSQL"},
	}

	t.Run("lists saved connections with a placeholder", func(t *testing.T) {
		html := render(t, StageConfigValues{ConnectionOptions: opts})
		for _, want := range []string{
			`<select id="cfg-connection" name="connection_id" required>`,
			`<option value="" disabled selected>Select a connection</option>`,
			`<option value="c-1">Main (SQLite3)</option>`,
			`<option value="c-2">Warehouse (PostgreSQL)</option>`,
			`href="/connections"`,
		} {
			if !strings.Contains(html, want) {
				t.Errorf("expected %q, got: %s", want, html)
			}
		}
		if strings.Contains(html, `name="driver"`) || strings.Contains(html, `name="dsn"`) {
			t.Errorf("a stage with a saved connection must not carry inline driver/dsn inputs")
		}
	})

	t.Run("preselects the saved connection", func(t *testing.T) {
		html := render(t, StageConfigValues{ConnectionID: "c-2", ConnectionOptions: opts})
		if !strings.Contains(html, `<option value="c-2" selected>`) {
			t.Errorf("expected c-2 to be preselected, got: %s", html)
		}
		if strings.Contains(html, `value="" disabled selected`) {
			t.Errorf("placeholder must not be selected when a connection is chosen")
		}
	})

	t.Run("legacy inline connection is kept as an option", func(t *testing.T) {
		html := render(t, StageConfigValues{DSN: "old.sqlite", ConnectionOptions: opts})
		for _, want := range []string{
			`<option value="__legacy__" selected>Legacy: sqlite3 · old.sqlite</option>`,
			`<input type="hidden" name="driver" value="">`,
			`<input type="hidden" name="dsn" value="old.sqlite">`,
			`<option value="c-1">Main (SQLite3)</option>`,
		} {
			if !strings.Contains(html, want) {
				t.Errorf("expected %q, got: %s", want, html)
			}
		}
	})

	t.Run("no saved connections shows a hint", func(t *testing.T) {
		html := render(t, StageConfigValues{})
		if !strings.Contains(html, "No saved connections yet") {
			t.Errorf("expected empty-state hint, got: %s", html)
		}
	})
}

func TestStageConfigFields_DBStagesUseConnectionSelect(t *testing.T) {
	for _, stageType := range []string{"db_source", "db_sink"} {
		var buf bytes.Buffer
		vals := StageConfigValues{ConnectionID: "c-1", ConnectionOptions: []ConnectionOption{{ID: "c-1", Name: "Main", DriverLabel: "SQLite3"}}}
		if err := StageConfigFieldsWithValues(stageType, vals, nil).Render(context.Background(), &buf); err != nil {
			t.Fatalf("failed to render %s fields: %v", stageType, err)
		}
		html := buf.String()
		if !strings.Contains(html, `<option value="c-1" selected>`) {
			t.Errorf("%s: expected the saved connection to be preselected, got: %s", stageType, html)
		}
		if strings.Contains(html, `id="cfg-driver"`) || strings.Contains(html, `id="cfg-dsn"`) {
			t.Errorf("%s: driver and DSN inputs belong to the connection form now", stageType)
		}
	}
}
