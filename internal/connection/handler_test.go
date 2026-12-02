package connection

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func setupTestHandler(t *testing.T, usage UsageFunc) (*Handler, *SQLiteRepository) {
	t.Helper()
	repo := setupTestRepo(t)
	return NewHandler(repo, usage), repo
}

func formRequest(method, target string, form url.Values, id string) *http.Request {
	req := httptest.NewRequest(method, target, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if id != "" {
		req.SetPathValue("id", id)
	}
	return req
}

func TestHandler_Page(t *testing.T) {
	h, repo := setupTestHandler(t, nil)
	_ = repo.Create(context.Background(), &Connection{ID: "c-1", Name: "Main", Driver: "sqlite3", DSN: "a.sqlite", Password: "secret"})

	rec := httptest.NewRecorder()
	h.Page(rec, httptest.NewRequest(http.MethodGet, "/connections", nil))

	body := rec.Body.String()
	for _, want := range []string{"<h1>Connections</h1>", `id="connections-workspace"`, `id="add-connection-btn"`, "Main", "SQLite3", "a.sqlite", `hx-get="/connections/c-1"`, `hx-delete="/connections/c-1"`, `href="/connections"`} {
		if !strings.Contains(body, want) {
			t.Errorf("expected page to contain %q", want)
		}
	}
	if strings.Contains(body, "secret") {
		t.Errorf("connections list must never show the password")
	}
}

func TestHandler_NewFormAndFields(t *testing.T) {
	h, _ := setupTestHandler(t, nil)

	rec := httptest.NewRecorder()
	h.NewForm(rec, httptest.NewRequest(http.MethodGet, "/connections/new", nil))
	body := rec.Body.String()
	for _, want := range []string{"Add Connection", `hx-post="/connections"`, `name="name"`, `<select id="conn-driver" name="driver"`, `value="sqlite3" selected`, `value="postgres"`, `id="conn-fields"`, `name="dsn"`} {
		if !strings.Contains(body, want) {
			t.Errorf("expected new form to contain %q, got: %s", want, body)
		}
	}

	rec = httptest.NewRecorder()
	h.Fields(rec, httptest.NewRequest(http.MethodGet, "/connections/fields?driver=sqlite3&dsn=kept.sqlite&name=x", nil))
	body = rec.Body.String()
	if !strings.Contains(body, `name="dsn"`) || !strings.Contains(body, `value="kept.sqlite"`) {
		t.Errorf("expected fields to keep the typed DSN, got: %s", body)
	}
	if strings.Contains(body, `name="name"`) || strings.Contains(body, `name="driver"`) {
		t.Errorf("expected only the connection fields, got: %s", body)
	}
}

func TestHandler_CreateUpdate(t *testing.T) {
	h, repo := setupTestHandler(t, nil)
	ctx := context.Background()

	rec := httptest.NewRecorder()
	h.Create(rec, formRequest(http.MethodPost, "/connections", url.Values{"name": {" Main "}, "driver": {"sqlite3"}, "dsn": {"a.sqlite"}}, ""))
	body := rec.Body.String()
	if !strings.Contains(body, "Main") || strings.Contains(body, `id="connection-form-card"`) {
		t.Fatalf("expected created connection listed and panel closed, got: %s", body)
	}
	list, _ := repo.List(ctx)
	if len(list) != 1 || list[0].Name != "Main" || list[0].DSN != "a.sqlite" || list[0].ID == "" {
		t.Fatalf("expected one saved connection, got %+v", list)
	}
	id := list[0].ID

	// Edit form prefills the saved values.
	req := httptest.NewRequest(http.MethodGet, "/connections/"+id, nil)
	req.SetPathValue("id", id)
	rec = httptest.NewRecorder()
	h.EditForm(rec, req)
	body = rec.Body.String()
	for _, want := range []string{"Edit Connection", `hx-put="/connections/` + id + `"`, `value="Main"`, `value="a.sqlite"`} {
		if !strings.Contains(body, want) {
			t.Errorf("expected edit form to contain %q, got: %s", want, body)
		}
	}

	rec = httptest.NewRecorder()
	h.Update(rec, formRequest(http.MethodPut, "/connections/"+id, url.Values{"name": {"Main"}, "driver": {"sqlite3"}, "dsn": {"b.sqlite"}}, id))
	got, _ := repo.GetByID(ctx, id)
	if got.DSN != "b.sqlite" {
		t.Errorf("expected update to persist, got %+v", got)
	}
}

func TestHandler_ValidationKeepsFormOpen(t *testing.T) {
	h, repo := setupTestHandler(t, nil)
	_ = repo.Create(context.Background(), &Connection{ID: "c-1", Name: "Main", Driver: "sqlite3", DSN: "a.sqlite"})

	tests := []struct {
		name    string
		form    url.Values
		wantMsg string
	}{
		{"missing name", url.Values{"driver": {"sqlite3"}, "dsn": {"x.sqlite"}}, "Name is required"},
		{"missing dsn", url.Values{"name": {"New"}, "driver": {"sqlite3"}}, "DSN is required"},
		{"unsupported driver", url.Values{"name": {"New"}, "driver": {"bogus"}, "dsn": {"x.sqlite"}}, "Unsupported driver"},
		{"bad port", url.Values{"name": {"New"}, "driver": {"sqlite3"}, "dsn": {"x.sqlite"}, "port": {"abc"}}, "Port must be a number"},
		{"duplicate name", url.Values{"name": {"main"}, "driver": {"sqlite3"}, "dsn": {"x.sqlite"}}, "already exists"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.Create(rec, formRequest(http.MethodPost, "/connections", tt.form, ""))
			body := rec.Body.String()
			for _, want := range []string{`id="connection-form-card"`, `role="alert"`, tt.wantMsg} {
				if !strings.Contains(body, want) {
					t.Errorf("expected %q in re-shown form, got: %s", want, body)
				}
			}
			if dsn := tt.form.Get("dsn"); dsn != "" && !strings.Contains(body, `value="`+dsn+`"`) {
				t.Errorf("expected typed DSN %q to be kept", dsn)
			}
		})
	}
	if list, _ := repo.List(context.Background()); len(list) != 1 {
		t.Errorf("expected no new connections to be saved, got %d", len(list))
	}
}

func TestHandler_Delete(t *testing.T) {
	ctx := context.Background()
	usage := func(_ context.Context, id string) ([]string, error) {
		if id == "used" {
			return []string{"ETL A", "ETL B"}, nil
		}
		if id == "broken" {
			return nil, errors.New("boom")
		}
		return nil, nil
	}
	h, repo := setupTestHandler(t, usage)
	for _, id := range []string{"used", "free", "broken"} {
		_ = repo.Create(ctx, &Connection{ID: id, Name: id, Driver: "sqlite3", DSN: id + ".sqlite"})
	}

	del := func(id string) string {
		req := httptest.NewRequest(http.MethodDelete, "/connections/"+id, nil)
		req.SetPathValue("id", id)
		rec := httptest.NewRecorder()
		h.Delete(rec, req)
		return rec.Body.String()
	}

	body := del("used")
	if !strings.Contains(body, `role="alert"`) || !strings.Contains(body, "ETL A, ETL B") {
		t.Errorf("expected delete of a used connection to be blocked naming pipelines, got: %s", body)
	}
	if _, err := repo.GetByID(ctx, "used"); err != nil {
		t.Errorf("used connection must not be deleted: %v", err)
	}

	if body := del("broken"); !strings.Contains(body, "Failed to check") {
		t.Errorf("expected usage check failure to block delete, got: %s", body)
	}
	if _, err := repo.GetByID(ctx, "broken"); err != nil {
		t.Errorf("connection must not be deleted when the usage check fails: %v", err)
	}

	body = del("free")
	if strings.Contains(body, `role="alert"`) || strings.Contains(body, `data-connection-id="free"`) {
		t.Errorf("expected free connection to be deleted and removed from the list, got: %s", body)
	}
	if _, err := repo.GetByID(ctx, "free"); !errors.Is(err, ErrNotFound) {
		t.Errorf("expected free connection to be deleted, got %v", err)
	}

	req := httptest.NewRequest(http.MethodDelete, "/connections/missing", nil)
	req.SetPathValue("id", "missing")
	rec := httptest.NewRecorder()
	h.Delete(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404 for a missing connection, got %d", rec.Code)
	}
}

func TestHandler_EditForm_NotFound(t *testing.T) {
	h, _ := setupTestHandler(t, nil)
	req := httptest.NewRequest(http.MethodGet, "/connections/missing", nil)
	req.SetPathValue("id", "missing")
	rec := httptest.NewRecorder()
	h.EditForm(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", rec.Code)
	}
}

func TestHandler_Postgres(t *testing.T) {
	h, repo := setupTestHandler(t, nil)
	ctx := context.Background()

	// Switching the driver to PostgreSQL shows the network fields with the default port.
	rec := httptest.NewRecorder()
	h.Fields(rec, httptest.NewRequest(http.MethodGet, "/connections/fields?driver=postgres&dsn=a.sqlite", nil))
	body := rec.Body.String()
	for _, want := range []string{`name="host"`, `name="port" value="5432"`, `name="username"`, `type="password" name="password"`, `name="database"`} {
		if !strings.Contains(body, want) {
			t.Errorf("expected %q, got: %s", want, body)
		}
	}
	if strings.Contains(body, `name="dsn"`) {
		t.Errorf("PostgreSQL must not show the DSN input")
	}

	// Typed values survive switching back and forth.
	rec = httptest.NewRecorder()
	h.Fields(rec, httptest.NewRequest(http.MethodGet, "/connections/fields?driver=postgres&host=db.local&port=6543", nil))
	if !strings.Contains(rec.Body.String(), `value="db.local"`) || !strings.Contains(rec.Body.String(), `value="6543"`) {
		t.Errorf("expected typed host/port to be kept, got: %s", rec.Body.String())
	}

	// Validation keeps the form open with the typed values.
	bad := url.Values{"name": {"PG"}, "driver": {"postgres"}, "host": {"db.local"}, "port": {"5432"}, "username": {"etl"}}
	rec = httptest.NewRecorder()
	h.Create(rec, formRequest(http.MethodPost, "/connections", bad, ""))
	body = rec.Body.String()
	for _, want := range []string{`role="alert"`, "Database is required", `value="db.local"`, `value="etl"`} {
		if !strings.Contains(body, want) {
			t.Errorf("expected %q in re-shown form, got: %s", want, body)
		}
	}
	bad.Set("database", "dw")
	bad.Set("port", "99999")
	rec = httptest.NewRecorder()
	h.Create(rec, formRequest(http.MethodPost, "/connections", bad, ""))
	if !strings.Contains(rec.Body.String(), "Port must be a number between 1 and 65535") {
		t.Errorf("expected port range error, got: %s", rec.Body.String())
	}

	// A valid connection is saved without a DSN; the list shows no password.
	good := url.Values{"name": {"PG"}, "driver": {"postgres"}, "dsn": {"stale.sqlite"}, "host": {"db.local"}, "username": {"etl"}, "password": {"s3cr@t"}, "database": {"dw"}}
	rec = httptest.NewRecorder()
	h.Create(rec, formRequest(http.MethodPost, "/connections", good, ""))
	body = rec.Body.String()
	if strings.Contains(body, `role="alert"`) {
		t.Fatalf("unexpected error: %s", body)
	}
	if !strings.Contains(body, "PostgreSQL") || !strings.Contains(body, "db.local:5432/dw") || strings.Contains(body, "s3cr@t") {
		t.Errorf("expected list with driver and password-free target, got: %s", body)
	}
	list, _ := repo.List(ctx)
	if len(list) != 1 {
		t.Fatalf("expected one connection, got %d", len(list))
	}
	got := list[0]
	if got.Driver != "postgres" || got.Host != "db.local" || got.Port != 5432 || got.Username != "etl" || got.Password != "s3cr@t" || got.Database != "dw" || got.DSN != "" {
		t.Errorf("unexpected saved connection: %+v", got)
	}

	// The Edit form prefills every field.
	req := httptest.NewRequest(http.MethodGet, "/connections/"+got.ID, nil)
	req.SetPathValue("id", got.ID)
	rec = httptest.NewRecorder()
	h.EditForm(rec, req)
	body = rec.Body.String()
	for _, want := range []string{`<option value="postgres" selected>`, `value="db.local"`, `value="5432"`, `value="etl"`, `value="s3cr@t"`, `value="dw"`} {
		if !strings.Contains(body, want) {
			t.Errorf("expected edit form to contain %q, got: %s", want, body)
		}
	}

	// Switching the saved connection back to sqlite3 drops the network fields.
	back := url.Values{"name": {"PG"}, "driver": {"sqlite3"}, "dsn": {"local.sqlite"}, "host": {"db.local"}, "password": {"s3cr@t"}}
	h.Update(httptest.NewRecorder(), formRequest(http.MethodPut, "/connections/"+got.ID, back, got.ID))
	got, _ = repo.GetByID(ctx, got.ID)
	if got.Driver != "sqlite3" || got.DSN != "local.sqlite" || got.Host != "" || got.Password != "" || got.Port != 0 {
		t.Errorf("expected sqlite3 connection without network fields, got %+v", got)
	}
}

func TestHandler_MySQLSQLServerOracle(t *testing.T) {
	h, repo := setupTestHandler(t, nil)
	ctx := context.Background()

	tests := []struct {
		driver, label, port, dbLabel string
	}{
		{"mysql", "MySQL", "3306", "Database"},
		{"sqlserver", "Microsoft SQL Server", "1433", "Database"},
		{"oracle", "Oracle", "1521", "Service name"},
	}
	for _, tt := range tests {
		t.Run(tt.driver, func(t *testing.T) {
			// Switching to the driver shows the network fields with its default port.
			rec := httptest.NewRecorder()
			h.Fields(rec, httptest.NewRequest(http.MethodGet, "/connections/fields?driver="+tt.driver+"&dsn=a.sqlite", nil))
			body := rec.Body.String()
			for _, want := range []string{`name="host"`, `name="port" value="` + tt.port + `"`, `name="username"`, `type="password" name="password"`, ">" + tt.dbLabel + "</label>", `name="database"`} {
				if !strings.Contains(body, want) {
					t.Errorf("expected %q, got: %s", want, body)
				}
			}
			if strings.Contains(body, `name="dsn"`) {
				t.Errorf("%s must not show the DSN input", tt.label)
			}

			// Missing fields keep the form open.
			bad := url.Values{"name": {tt.label + " bad"}, "driver": {tt.driver}, "host": {"db.local"}, "port": {tt.port}, "database": {"dw"}}
			rec = httptest.NewRecorder()
			h.Create(rec, formRequest(http.MethodPost, "/connections", bad, ""))
			if !strings.Contains(rec.Body.String(), "Username is required") {
				t.Errorf("expected username error, got: %s", rec.Body.String())
			}

			// Saving stores the fields, lists the target without the password and prefills Edit.
			good := url.Values{"name": {tt.label}, "driver": {tt.driver}, "host": {"db.local"}, "port": {tt.port}, "username": {"etl"}, "password": {"s3cret"}, "database": {"dw"}, "dsn": {"ignored.sqlite"}}
			rec = httptest.NewRecorder()
			h.Create(rec, formRequest(http.MethodPost, "/connections", good, ""))
			body = rec.Body.String()
			if !strings.Contains(body, "db.local:"+tt.port+"/dw") || strings.Contains(body, "s3cret") {
				t.Errorf("expected the target without the password in the list, got: %s", body)
			}

			var saved *Connection
			conns, _ := repo.List(ctx)
			for _, c := range conns {
				if c.Name == tt.label {
					saved = c
				}
			}
			if saved == nil {
				t.Fatalf("connection %q was not saved", tt.label)
			}
			if saved.Driver != tt.driver || saved.DSN != "" || saved.Host != "db.local" || saved.Username != "etl" || saved.Password != "s3cret" || saved.Database != "dw" {
				t.Errorf("unexpected saved connection %+v", saved)
			}

			rec = httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/connections/"+saved.ID, nil)
			req.SetPathValue("id", saved.ID)
			h.EditForm(rec, req)
			for _, want := range []string{`value="` + tt.driver + `" selected`, `value="db.local"`, `value="` + tt.port + `"`, `value="etl"`, `value="dw"`} {
				if !strings.Contains(rec.Body.String(), want) {
					t.Errorf("expected edit form to contain %q", want)
				}
			}
		})
	}
}
