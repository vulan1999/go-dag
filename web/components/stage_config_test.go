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
		for _, want := range []string{`name="driver"`, `name="dsn"`, `name="query"`, `name="columns"`} {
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

func TestDriverSelect_Render(t *testing.T) {
	render := func(t *testing.T, driver string) string {
		t.Helper()
		var buf bytes.Buffer
		if err := DriverSelect(driver).Render(context.Background(), &buf); err != nil {
			t.Fatalf("failed to render driver select: %v", err)
		}
		return buf.String()
	}

	t.Run("lists every supported driver and swaps connection fields", func(t *testing.T) {
		html := render(t, "")
		for _, want := range []string{
			`<select id="cfg-driver" name="driver"`,
			`hx-get="/stages/connection-fields"`,
			`hx-target="#cfg-connection-fields"`,
			`value="sqlite3"`, ">SQLite3<",
			`value="postgres"`, ">PostgreSQL<",
			`value="sqlserver"`, ">Microsoft SQL Server<",
			`value="mysql"`, ">MySQL<",
			`value="oracle"`, ">Oracle<",
		} {
			if !strings.Contains(html, want) {
				t.Errorf("expected driver select to contain %q, got: %s", want, html)
			}
		}
		if got := strings.Count(html, "<option"); got != 5 {
			t.Errorf("expected 5 driver options, got %d", got)
		}
	})

	t.Run("empty driver preselects sqlite3", func(t *testing.T) {
		html := render(t, "")
		if !strings.Contains(html, `value="sqlite3" selected`) {
			t.Errorf("expected sqlite3 to be preselected, got: %s", html)
		}
		if strings.Count(html, "selected") != 1 {
			t.Errorf("expected exactly one selected option, got: %s", html)
		}
	})

	t.Run("saved driver is preselected", func(t *testing.T) {
		html := render(t, "mysql")
		if !strings.Contains(html, `value="mysql" selected`) || strings.Contains(html, `value="sqlite3" selected`) {
			t.Errorf("expected mysql to be preselected, got: %s", html)
		}
	})
}

func TestConnectionFields_Render(t *testing.T) {
	for _, driver := range []string{"", "sqlite3", "postgres"} {
		var buf bytes.Buffer
		if err := ConnectionFields(driver, StageConfigValues{DSN: "db_a.sqlite"}).Render(context.Background(), &buf); err != nil {
			t.Fatalf("failed to render connection fields: %v", err)
		}
		html := buf.String()
		if !strings.Contains(html, `name="dsn"`) || !strings.Contains(html, `value="db_a.sqlite"`) {
			t.Errorf("driver %q: expected DSN input with typed value, got: %s", driver, html)
		}
	}
}

func TestStageConfigFields_DBStagesUseDriverSelect(t *testing.T) {
	for _, stageType := range []string{"db_source", "db_sink"} {
		var buf bytes.Buffer
		vals := StageConfigValues{Driver: "postgres", DSN: "x"}
		if err := StageConfigFieldsWithValues(stageType, vals, nil).Render(context.Background(), &buf); err != nil {
			t.Fatalf("failed to render %s fields: %v", stageType, err)
		}
		html := buf.String()
		for _, want := range []string{`<select id="cfg-driver"`, `value="postgres" selected`, `id="cfg-connection-fields"`, `name="dsn"`} {
			if !strings.Contains(html, want) {
				t.Errorf("%s: expected %q, got: %s", stageType, want, html)
			}
		}
		if strings.Contains(html, `<input id="cfg-driver"`) {
			t.Errorf("%s: driver must no longer be a free-text input", stageType)
		}
	}
}
