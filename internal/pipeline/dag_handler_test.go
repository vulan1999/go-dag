package pipeline

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vulan1999/go-dag/internal/connection"
)

func setupDAGTestHandler(t *testing.T) (*Handler, *Pipeline, func()) {
	t.Helper()
	repo, cleanup := setupTestDB(t)
	conns, err := connection.NewSQLiteRepository(repo.db)
	if err != nil {
		cleanup()
		t.Fatalf("failed to init connection repository: %v", err)
	}
	h := NewHandler(repo, conns)

	p := &Pipeline{
		ID:    "pipe-1",
		Name:  "ETL Pipeline",
		Nodes: []Node{},
		Edges: []Edge{},
	}
	if err := repo.Create(context.Background(), p); err != nil {
		cleanup()
		t.Fatalf("failed to create test pipeline: %v", err)
	}
	return h, p, cleanup
}

func TestHandler_GetDAG(t *testing.T) {
	h, _, cleanup := setupDAGTestHandler(t)
	defer cleanup()

	req := httptest.NewRequest(http.MethodGet, "/pipelines/pipe-1/dag", nil)
	req.SetPathValue("id", "pipe-1")
	rec := httptest.NewRecorder()

	h.GetDAG(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "ETL Pipeline") || !strings.Contains(body, `id="dag-workspace"`) {
		t.Errorf("expected DAG page to contain pipeline name and workspace, got: %s", body)
	}
}

func TestHandler_GetDAG_NotFound(t *testing.T) {
	h, _, cleanup := setupDAGTestHandler(t)
	defer cleanup()

	req := httptest.NewRequest(http.MethodGet, "/pipelines/missing/dag", nil)
	req.SetPathValue("id", "missing")
	rec := httptest.NewRecorder()

	h.GetDAG(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestHandler_AddAndDeleteNode(t *testing.T) {
	h, _, cleanup := setupDAGTestHandler(t)
	defer cleanup()

	// Add node
	form := url.Values{}
	form.Set("id", "extract")
	form.Set("type", "source")
	form.Set("config", `{"table":"users"}`)

	req := httptest.NewRequest(http.MethodPost, "/pipelines/pipe-1/nodes", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetPathValue("id", "pipe-1")
	rec := httptest.NewRecorder()

	h.AddNode(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "extract") {
		t.Fatalf("expected workspace to render added node")
	}

	// Duplicate node should render error message without saving
	reqDup := httptest.NewRequest(http.MethodPost, "/pipelines/pipe-1/nodes", strings.NewReader(form.Encode()))
	reqDup.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqDup.SetPathValue("id", "pipe-1")
	recDup := httptest.NewRecorder()

	h.AddNode(recDup, reqDup)
	if !strings.Contains(recDup.Body.String(), "Stage ID already exists") {
		t.Errorf("expected duplicate error message, got: %s", recDup.Body.String())
	}

	// Delete node
	reqDel := httptest.NewRequest(http.MethodDelete, "/pipelines/pipe-1/nodes/extract", nil)
	reqDel.SetPathValue("id", "pipe-1")
	reqDel.SetPathValue("nodeId", "extract")
	recDel := httptest.NewRecorder()

	h.DeleteNode(recDel, reqDel)
	if recDel.Code != http.StatusOK {
		t.Fatalf("expected 200 on delete, got %d", recDel.Code)
	}
	if strings.Contains(recDel.Body.String(), `data-node-id="extract"`) {
		t.Errorf("expected node to be removed from workspace")
	}
}

func TestHandler_AddAndDeleteEdge_CycleValidation(t *testing.T) {
	h, _, cleanup := setupDAGTestHandler(t)
	defer cleanup()

	// Seed two nodes
	for _, n := range []struct{ id, typ string }{{"a", "source"}, {"b", "sink"}} {
		f := url.Values{"id": {n.id}, "type": {n.typ}, "config": {"{}"}}
		r := httptest.NewRequest(http.MethodPost, "/pipelines/pipe-1/nodes", strings.NewReader(f.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.SetPathValue("id", "pipe-1")
		h.AddNode(httptest.NewRecorder(), r)
	}

	// Add valid edge a -> b
	edgeForm := url.Values{"from": {"a"}, "to": {"b"}}
	req := httptest.NewRequest(http.MethodPost, "/pipelines/pipe-1/edges", strings.NewReader(edgeForm.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetPathValue("id", "pipe-1")
	rec := httptest.NewRecorder()
	h.AddEdge(rec, req)

	if !strings.Contains(rec.Body.String(), "Valid DAG") {
		t.Fatalf("expected Valid DAG after adding a -> b")
	}

	// Attempt cycle b -> a
	cycleForm := url.Values{"from": {"b"}, "to": {"a"}}
	reqCycle := httptest.NewRequest(http.MethodPost, "/pipelines/pipe-1/edges", strings.NewReader(cycleForm.Encode()))
	reqCycle.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqCycle.SetPathValue("id", "pipe-1")
	recCycle := httptest.NewRecorder()
	h.AddEdge(recCycle, reqCycle)

	if !strings.Contains(recCycle.Body.String(), "cycle detected in DAG") {
		t.Errorf("expected cycle error message, got: %s", recCycle.Body.String())
	}

	// Delete edge a -> b
	reqDel := httptest.NewRequest(http.MethodDelete, "/pipelines/pipe-1/edges?from=a&to=b", nil)
	reqDel.SetPathValue("id", "pipe-1")
	recDel := httptest.NewRecorder()
	h.DeleteEdge(recDel, reqDel)

	if recDel.Code != http.StatusOK {
		t.Fatalf("expected 200 on delete edge, got %d", recDel.Code)
	}
	if strings.Contains(recDel.Body.String(), `class="edge-item"`) {
		t.Errorf("expected edge list to be empty after removal")
	}
}

func TestHandler_StageConfigFieldsAndTransformedColumns(t *testing.T) {
	h, _, cleanup := setupDAGTestHandler(t)
	defer cleanup()

	// 1. Add db_source using structured form fields
	srcForm := url.Values{
		"id":      {"src_a"},
		"type":    {"db_source"},
		"driver":  {"sqlite3"},
		"dsn":     {"db_a.sqlite"},
		"query":   {"SELECT id, name FROM users"},
		"columns": {"id, name"},
	}
	r1 := httptest.NewRequest(http.MethodPost, "/pipelines/pipe-1/nodes", strings.NewReader(srcForm.Encode()))
	r1.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r1.SetPathValue("id", "pipe-1")
	rec1 := httptest.NewRecorder()
	h.AddNode(rec1, r1)

	if !strings.Contains(rec1.Body.String(), "col-chip") || !strings.Contains(rec1.Body.String(), "name") {
		t.Fatalf("expected db_source columns to render on node card, got: %s", rec1.Body.String())
	}

	// 2. Add transform renaming name -> full_name
	trForm := url.Values{
		"id":     {"tr_1"},
		"type":   {"transform"},
		"rename": {`{"name":"full_name"}`},
		"set":    {`{}`},
	}
	r2 := httptest.NewRequest(http.MethodPost, "/pipelines/pipe-1/nodes", strings.NewReader(trForm.Encode()))
	r2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r2.SetPathValue("id", "pipe-1")
	rec2 := httptest.NewRecorder()
	h.AddNode(rec2, r2)

	if !strings.Contains(rec2.Body.String(), "name -&gt; full_name") && !strings.Contains(rec2.Body.String(), "name -> full_name") {
		t.Fatalf("expected transform rename chip on node card, got: %s", rec2.Body.String())
	}

	// 3. Request GetStageConfigFields for db_sink and verify transformed columns are shown
	r3 := httptest.NewRequest(http.MethodGet, "/pipelines/pipe-1/stages/config-fields?type=db_sink", nil)
	r3.SetPathValue("id", "pipe-1")
	rec3 := httptest.NewRecorder()
	h.GetStageConfigFields(rec3, r3)

	if rec3.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec3.Code)
	}
	if !strings.Contains(rec3.Body.String(), "id, full_name") {
		t.Errorf("expected db_sink config fields to show transformed columns 'id, full_name', got: %s", rec3.Body.String())
	}

	// 4. GetNode returns pre-filled edit card
	rGet := httptest.NewRequest(http.MethodGet, "/pipelines/pipe-1/nodes/src_a", nil)
	rGet.SetPathValue("id", "pipe-1")
	rGet.SetPathValue("nodeId", "src_a")
	recGet := httptest.NewRecorder()
	h.GetNode(recGet, rGet)

	if recGet.Code != http.StatusOK {
		t.Fatalf("expected 200 from GetNode, got %d", recGet.Code)
	}
	if !strings.Contains(recGet.Body.String(), "db_a.sqlite") || !strings.Contains(recGet.Body.String(), `hx-put="/pipelines/pipe-1/nodes/src_a"`) {
		t.Errorf("expected GetNode to render pre-filled edit card, got: %s", recGet.Body.String())
	}

	// 5. UpdateNode updates node properties and refreshes workspace
	updForm := url.Values{
		"type":    {"db_source"},
		"driver":  {"sqlite3"},
		"dsn":     {"db_a_v2.sqlite"},
		"query":   {"SELECT id, name, email FROM users"},
		"columns": {"id, name, email"},
	}
	rUpd := httptest.NewRequest(http.MethodPut, "/pipelines/pipe-1/nodes/src_a", strings.NewReader(updForm.Encode()))
	rUpd.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rUpd.SetPathValue("id", "pipe-1")
	rUpd.SetPathValue("nodeId", "src_a")
	recUpd := httptest.NewRecorder()
	h.UpdateNode(recUpd, rUpd)

	if recUpd.Code != http.StatusOK {
		t.Fatalf("expected 200 from UpdateNode, got %d", recUpd.Code)
	}
	if !strings.Contains(recUpd.Body.String(), "email") || strings.Contains(recUpd.Body.String(), "dag-node-config") {
		t.Errorf("expected UpdateNode to render updated column chip without raw JSON, got: %s", recUpd.Body.String())
	}

	// Verify GetNode reflects the persisted update
	recGet2 := httptest.NewRequest(http.MethodGet, "/pipelines/pipe-1/nodes/src_a", nil)
	recGet2.SetPathValue("id", "pipe-1")
	recGet2.SetPathValue("nodeId", "src_a")
	wGet2 := httptest.NewRecorder()
	h.GetNode(wGet2, recGet2)
	if !strings.Contains(wGet2.Body.String(), "db_a_v2.sqlite") {
		t.Errorf("expected GetNode after update to contain db_a_v2.sqlite, got: %s", wGet2.Body.String())
	}
}

func TestHandler_GetSQLColumns_And_AutoFillOnAdd(t *testing.T) {
	h, _, cleanup := setupDAGTestHandler(t)
	defer cleanup()

	// Test GetSQLColumns with nested query
	q := url.QueryEscape("SELECT id, total_amount FROM (SELECT user_id AS id, SUM(amount) AS total_amount FROM orders GROUP BY user_id) sub")
	req := httptest.NewRequest(http.MethodGet, "/stages/sql-columns?query="+q, nil)
	rec := httptest.NewRecorder()
	h.GetSQLColumns(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `value="id, total_amount"`) {
		t.Errorf("expected auto-filled columns input, got: %s", rec.Body.String())
	}

	// Test AddNode with db_source and empty columns auto-fills from SQL
	srcForm := url.Values{
		"id":     {"src_auto"},
		"type":   {"db_source"},
		"driver": {"sqlite3"},
		"dsn":    {"db_a.sqlite"},
		"query":  {"WITH cte AS (SELECT 1) SELECT u.id, u.email AS contact_email FROM users u"},
	}
	rAdd := httptest.NewRequest(http.MethodPost, "/pipelines/pipe-1/nodes", strings.NewReader(srcForm.Encode()))
	rAdd.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rAdd.SetPathValue("id", "pipe-1")
	recAdd := httptest.NewRecorder()
	h.AddNode(recAdd, rAdd)

	if !strings.Contains(recAdd.Body.String(), "contact_email") {
		t.Errorf("expected auto-filled contact_email chip on node card, got: %s", recAdd.Body.String())
	}

	// Test AddNode with transform column mapping arrays
	trForm := url.Values{
		"id":            {"tr_map"},
		"type":          {"transform"},
		"rename_from[]": {"id", "contact_email"},
		"rename_to[]":   {"id", "email"},
		"set_key[]":     {"env"},
		"set_val[]":     {"prod"},
	}
	rTr := httptest.NewRequest(http.MethodPost, "/pipelines/pipe-1/nodes", strings.NewReader(trForm.Encode()))
	rTr.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rTr.SetPathValue("id", "pipe-1")
	recTr := httptest.NewRecorder()
	h.AddNode(recTr, rTr)

	bodyTr := recTr.Body.String()
	if !strings.Contains(bodyTr, "contact_email -&gt; email") && !strings.Contains(bodyTr, "contact_email -> email") {
		t.Errorf("expected rename chip contact_email -> email, got: %s", bodyTr)
	}
	if !strings.Contains(bodyTr, "+env") {
		t.Errorf("expected static field chip +env, got: %s", bodyTr)
	}
}

func TestHandler_NewPage_And_FormCreateRedirect(t *testing.T) {
	h, _, cleanup := setupDAGTestHandler(t)
	defer cleanup()

	reqNew := httptest.NewRequest(http.MethodGet, "/pipelines/new", nil)
	recNew := httptest.NewRecorder()
	h.NewPage(recNew, reqNew)
	if recNew.Code != http.StatusOK {
		t.Fatalf("expected 200 from NewPage, got %d", recNew.Code)
	}
	if !strings.Contains(recNew.Body.String(), `action="/pipelines"`) || !strings.Contains(recNew.Body.String(), `id="dag-workspace"`) {
		t.Errorf("expected NewPage to render create form with DAG workspace")
	}

	form := url.Values{"name": {"My New ETL"}}
	reqCreate := httptest.NewRequest(http.MethodPost, "/pipelines", strings.NewReader(form.Encode()))
	reqCreate.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recCreate := httptest.NewRecorder()
	h.Create(recCreate, reqCreate)

	if recCreate.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 redirect on HTML form create, got %d", recCreate.Code)
	}
	loc := recCreate.Header().Get("Location")
	if !strings.HasPrefix(loc, "/pipelines/") || !strings.HasSuffix(loc, "/dag") {
		t.Errorf("expected redirect to /pipelines/{id}/dag, got %q", loc)
	}
}

func postForm(t *testing.T, method, target string, form url.Values, pathValues map[string]string) *http.Request {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for k, v := range pathValues {
		req.SetPathValue(k, v)
	}
	return req
}

func TestHandler_NewStageForm(t *testing.T) {
	h, _, cleanup := setupDAGTestHandler(t)
	defer cleanup()

	req := httptest.NewRequest(http.MethodGet, "/pipelines/pipe-1/stages/new", nil)
	req.SetPathValue("id", "pipe-1")
	rec := httptest.NewRecorder()
	h.NewStageForm(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{`id="node-add-card"`, `hx-post="/pipelines/pipe-1/nodes"`, `id="stage-config-fields"`} {
		if !strings.Contains(body, want) {
			t.Errorf("expected Add Stage form to contain %q, got: %s", want, body)
		}
	}
	if strings.Contains(body, `id="dag-workspace"`) {
		t.Errorf("expected only the Add Stage form, not the whole workspace")
	}

	// Unknown pipeline
	reqMissing := httptest.NewRequest(http.MethodGet, "/pipelines/missing/stages/new", nil)
	reqMissing.SetPathValue("id", "missing")
	recMissing := httptest.NewRecorder()
	h.NewStageForm(recMissing, reqMissing)
	if recMissing.Code != http.StatusNotFound {
		t.Errorf("expected 404 for unknown pipeline, got %d", recMissing.Code)
	}
}

func TestHandler_AddNode_StagePanel(t *testing.T) {
	h, _, cleanup := setupDAGTestHandler(t)
	defer cleanup()
	path := map[string]string{"id": "pipe-1"}

	// Validation error keeps the Add Stage form open with the error and typed values.
	bad := url.Values{
		"id":     {"load"},
		"type":   {"db_sink"},
		"driver": {"sqlite3"},
		"dsn":    {"db_b.sqlite"},
		// missing table → stage validation fails
	}
	rec := httptest.NewRecorder()
	h.AddNode(rec, postForm(t, http.MethodPost, "/pipelines/pipe-1/nodes", bad, path))
	body := rec.Body.String()
	for _, want := range []string{`id="dag-workspace"`, `id="node-add-card"`, `role="alert"`, `value="load"`, `<option value="db_sink" selected>`, "db_b.sqlite"} {
		if !strings.Contains(body, want) {
			t.Errorf("expected failed add to keep form open with %q, got: %s", want, body)
		}
	}
	if strings.Contains(body, `data-node-id="load"`) {
		t.Errorf("expected invalid stage not to be added")
	}

	// Success closes the panel.
	good := url.Values{
		"id":      {"src_a"},
		"type":    {"db_source"},
		"driver":  {"sqlite3"},
		"dsn":     {"db_a.sqlite"},
		"query":   {"SELECT id FROM users"},
		"columns": {"id"},
	}
	rec = httptest.NewRecorder()
	h.AddNode(rec, postForm(t, http.MethodPost, "/pipelines/pipe-1/nodes", good, path))
	body = rec.Body.String()
	if !strings.Contains(body, `data-node-id="src_a"`) {
		t.Fatalf("expected stage to be added, got: %s", body)
	}
	if strings.Contains(body, `id="node-add-card"`) {
		t.Errorf("expected successful add to close the stage panel")
	}

	// Duplicate ID keeps the form open with the error.
	rec = httptest.NewRecorder()
	h.AddNode(rec, postForm(t, http.MethodPost, "/pipelines/pipe-1/nodes", good, path))
	body = rec.Body.String()
	if !strings.Contains(body, `id="node-add-card"`) || !strings.Contains(body, "Stage ID already exists: src_a") {
		t.Errorf("expected duplicate error inside the Add Stage form, got: %s", body)
	}
}

func TestHandler_UpdateNode_StagePanel(t *testing.T) {
	h, _, cleanup := setupDAGTestHandler(t)
	defer cleanup()

	src := url.Values{
		"id":      {"src_a"},
		"type":    {"db_source"},
		"driver":  {"sqlite3"},
		"dsn":     {"db_a.sqlite"},
		"query":   {"SELECT id FROM users"},
		"columns": {"id"},
	}
	h.AddNode(httptest.NewRecorder(), postForm(t, http.MethodPost, "/pipelines/pipe-1/nodes", src, map[string]string{"id": "pipe-1"}))
	nodePath := map[string]string{"id": "pipe-1", "nodeId": "src_a"}

	// GetNode marks the stage as selected.
	getReq := httptest.NewRequest(http.MethodGet, "/pipelines/pipe-1/nodes/src_a", nil)
	getReq.SetPathValue("id", "pipe-1")
	getReq.SetPathValue("nodeId", "src_a")
	getRec := httptest.NewRecorder()
	h.GetNode(getRec, getReq)
	if !strings.Contains(getRec.Body.String(), `data-selected-node="src_a"`) {
		t.Errorf("expected Edit Stage form to mark src_a as selected, got: %s", getRec.Body.String())
	}

	// Validation error keeps this stage's Edit Stage form open.
	bad := url.Values{"type": {"db_sink"}, "driver": {"sqlite3"}, "dsn": {"db_b.sqlite"}}
	rec := httptest.NewRecorder()
	h.UpdateNode(rec, postForm(t, http.MethodPut, "/pipelines/pipe-1/nodes/src_a", bad, nodePath))
	body := rec.Body.String()
	for _, want := range []string{`id="node-edit-card"`, `data-selected-node="src_a"`, `role="alert"`, "db_b.sqlite"} {
		if !strings.Contains(body, want) {
			t.Errorf("expected failed update to keep edit form open with %q, got: %s", want, body)
		}
	}
	if strings.Count(body, `class="card" id="node-`) != 1 {
		t.Errorf("expected exactly one stage form in the panel")
	}

	// Successful save closes the panel.
	good := url.Values{"type": {"db_source"}, "driver": {"sqlite3"}, "dsn": {"db_a2.sqlite"}, "query": {"SELECT id FROM users"}, "columns": {"id"}}
	rec = httptest.NewRecorder()
	h.UpdateNode(rec, postForm(t, http.MethodPut, "/pipelines/pipe-1/nodes/src_a", good, nodePath))
	body = rec.Body.String()
	if strings.Contains(body, `id="node-edit-card"`) || strings.Contains(body, "data-selected-node") {
		t.Errorf("expected successful save to close the stage panel, got: %s", body)
	}
}

func TestHandler_UnsupportedDriver_KeepsFormOpen(t *testing.T) {
	h, _, cleanup := setupDAGTestHandler(t)
	defer cleanup()

	add := url.Values{
		"id":     {"src_a"},
		"type":   {"db_source"},
		"driver": {"bogus"},
		"dsn":    {"db_a.sqlite"},
		"query":  {"SELECT id FROM users"},
	}
	rec := httptest.NewRecorder()
	h.AddNode(rec, postForm(t, http.MethodPost, "/pipelines/pipe-1/nodes", add, map[string]string{"id": "pipe-1"}))
	body := rec.Body.String()
	for _, want := range []string{`id="node-add-card"`, `role="alert"`, "Unsupported driver: bogus", `value="src_a"`, "db_a.sqlite"} {
		if !strings.Contains(body, want) {
			t.Errorf("expected failed add to keep form open with %q, got: %s", want, body)
		}
	}
	if strings.Contains(body, `data-node-id="src_a"`) {
		t.Errorf("stage with unsupported driver must not be added")
	}

	// Add a valid stage, then try to switch it to an unsupported driver.
	add.Set("driver", "sqlite3")
	h.AddNode(httptest.NewRecorder(), postForm(t, http.MethodPost, "/pipelines/pipe-1/nodes", add, map[string]string{"id": "pipe-1"}))
	upd := url.Values{"type": {"db_sink"}, "driver": {"bogus"}, "dsn": {"db_b.sqlite"}, "table": {"users"}, "columns": {"id"}}
	rec = httptest.NewRecorder()
	h.UpdateNode(rec, postForm(t, http.MethodPut, "/pipelines/pipe-1/nodes/src_a", upd, map[string]string{"id": "pipe-1", "nodeId": "src_a"}))
	body = rec.Body.String()
	for _, want := range []string{`id="node-edit-card"`, "Unsupported driver: bogus", "db_b.sqlite"} {
		if !strings.Contains(body, want) {
			t.Errorf("expected failed update to keep edit form open with %q, got: %s", want, body)
		}
	}
}

func TestHandler_GetNode_LegacyInlineConnection(t *testing.T) {
	h, p, cleanup := setupDAGTestHandler(t)
	defer cleanup()

	// A stage saved before the driver dropdown existed, with no driver set.
	p.Nodes = append(p.Nodes, Node{
		ID:     "legacy_src",
		Type:   "db_source",
		Config: []byte(`{"dsn":"old.sqlite","query":"SELECT id FROM users","columns":["id"]}`),
	})
	if err := h.repo.Update(context.Background(), p); err != nil {
		t.Fatalf("failed to save legacy stage: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/pipelines/pipe-1/nodes/legacy_src", nil)
	req.SetPathValue("id", "pipe-1")
	req.SetPathValue("nodeId", "legacy_src")
	rec := httptest.NewRecorder()
	h.GetNode(rec, req)

	body := rec.Body.String()
	for _, want := range []string{
		`<option value="__legacy__" selected>Legacy: sqlite3 · old.sqlite</option>`,
		`<input type="hidden" name="dsn" value="old.sqlite">`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("expected legacy stage edit form to contain %q, got: %s", want, body)
		}
	}
}

func saveTestConnection(t *testing.T, h *Handler, c connection.Connection) {
	t.Helper()
	if err := h.conns.Create(context.Background(), &c); err != nil {
		t.Fatalf("failed to save connection: %v", err)
	}
}

func TestHandler_StageWithSavedConnection(t *testing.T) {
	h, _, cleanup := setupDAGTestHandler(t)
	defer cleanup()
	saveTestConnection(t, h, connection.Connection{ID: "c-1", Name: "Main", Driver: "sqlite3", DSN: "main.sqlite"})
	saveTestConnection(t, h, connection.Connection{ID: "c-2", Name: "Backup", Driver: "sqlite3", DSN: "backup.sqlite"})
	pipePath := map[string]string{"id": "pipe-1"}
	nodePath := map[string]string{"id": "pipe-1", "nodeId": "src_a"}

	// The Add Stage form offers the saved connections.
	req := httptest.NewRequest(http.MethodGet, "/pipelines/pipe-1/stages/new", nil)
	req.SetPathValue("id", "pipe-1")
	rec := httptest.NewRecorder()
	h.NewStageForm(rec, req)
	for _, want := range []string{`name="connection_id"`, `<option value="c-1">Main (SQLite3)</option>`, `<option value="c-2">Backup (SQLite3)</option>`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("expected Add Stage form to contain %q, got: %s", want, rec.Body.String())
		}
	}

	// Adding a stage stores only the connection ID.
	add := url.Values{"id": {"src_a"}, "type": {"db_source"}, "connection_id": {"c-1"}, "query": {"SELECT id FROM users"}}
	rec = httptest.NewRecorder()
	h.AddNode(rec, postForm(t, http.MethodPost, "/pipelines/pipe-1/nodes", add, pipePath))
	if strings.Contains(rec.Body.String(), `role="alert"`) {
		t.Fatalf("unexpected error adding stage: %s", rec.Body.String())
	}
	p, _ := h.repo.GetByID(context.Background(), "pipe-1")
	var cfg map[string]any
	if err := json.Unmarshal(p.Nodes[0].Config, &cfg); err != nil {
		t.Fatalf("bad config: %v", err)
	}
	if cfg["connection_id"] != "c-1" {
		t.Errorf("expected connection_id c-1, got %v", cfg)
	}
	if _, ok := cfg["dsn"]; ok {
		t.Errorf("stage with a saved connection must not store a DSN, got %v", cfg)
	}
	if _, ok := cfg["driver"]; ok {
		t.Errorf("stage with a saved connection must not store a driver, got %v", cfg)
	}

	// The Edit form preselects the saved connection.
	getReq := httptest.NewRequest(http.MethodGet, "/pipelines/pipe-1/nodes/src_a", nil)
	getReq.SetPathValue("id", "pipe-1")
	getReq.SetPathValue("nodeId", "src_a")
	rec = httptest.NewRecorder()
	h.GetNode(rec, getReq)
	if !strings.Contains(rec.Body.String(), `<option value="c-1" selected>Main (SQLite3)</option>`) {
		t.Errorf("expected Edit form to preselect Main, got: %s", rec.Body.String())
	}

	// Switching to another saved connection is saved.
	upd := url.Values{"type": {"db_source"}, "connection_id": {"c-2"}, "query": {"SELECT id FROM users"}}
	h.UpdateNode(httptest.NewRecorder(), postForm(t, http.MethodPut, "/pipelines/pipe-1/nodes/src_a", upd, nodePath))
	p, _ = h.repo.GetByID(context.Background(), "pipe-1")
	if !strings.Contains(string(p.Nodes[0].Config), `"connection_id":"c-2"`) {
		t.Errorf("expected stage to switch to c-2, got %s", p.Nodes[0].Config)
	}

	// Deleting a used connection is reported by PipelinesUsingConnection.
	used, err := PipelinesUsingConnection(context.Background(), h.repo, "c-2")
	if err != nil || len(used) != 1 || used[0] != "ETL Pipeline" {
		t.Errorf("expected c-2 to be used by ETL Pipeline, got %v (err %v)", used, err)
	}
}

func TestHandler_StageConnectionValidation(t *testing.T) {
	h, _, cleanup := setupDAGTestHandler(t)
	defer cleanup()
	saveTestConnection(t, h, connection.Connection{ID: "c-1", Name: "Main", Driver: "sqlite3", DSN: "main.sqlite"})
	pipePath := map[string]string{"id": "pipe-1"}

	tests := []struct {
		name    string
		form    url.Values
		wantMsg string
	}{
		{"unknown connection", url.Values{"id": {"s"}, "type": {"db_sink"}, "connection_id": {"missing"}, "table": {"users_out"}, "columns": {"id"}}, "Unknown connection: missing"},
		{"no connection", url.Values{"id": {"s"}, "type": {"db_sink"}, "table": {"users_out"}, "columns": {"id"}}, "Connection is required"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.AddNode(rec, postForm(t, http.MethodPost, "/pipelines/pipe-1/nodes", tt.form, pipePath))
			body := rec.Body.String()
			for _, want := range []string{`id="node-add-card"`, `role="alert"`, tt.wantMsg, `value="users_out"`, `<option value="c-1">Main (SQLite3)</option>`} {
				if !strings.Contains(body, want) {
					t.Errorf("expected %q in re-shown form, got: %s", want, body)
				}
			}
		})
	}
}

func TestHandler_LegacyStageKeepsInlineConnection(t *testing.T) {
	h, p, cleanup := setupDAGTestHandler(t)
	defer cleanup()
	saveTestConnection(t, h, connection.Connection{ID: "c-1", Name: "Main", Driver: "sqlite3", DSN: "main.sqlite"})
	p.Nodes = append(p.Nodes, Node{
		ID:     "legacy_sink",
		Type:   "db_sink",
		Config: []byte(`{"driver":"sqlite3","dsn":"old.sqlite","table":"users","columns":["id"]}`),
	})
	if err := h.repo.Update(context.Background(), p); err != nil {
		t.Fatalf("failed to save legacy stage: %v", err)
	}
	nodePath := map[string]string{"id": "pipe-1", "nodeId": "legacy_sink"}

	// Saving with the legacy option keeps the inline driver + DSN.
	keep := url.Values{"type": {"db_sink"}, "connection_id": {"__legacy__"}, "driver": {"sqlite3"}, "dsn": {"old.sqlite"}, "table": {"users2"}, "columns": {"id"}}
	rec := httptest.NewRecorder()
	h.UpdateNode(rec, postForm(t, http.MethodPut, "/pipelines/pipe-1/nodes/legacy_sink", keep, nodePath))
	if strings.Contains(rec.Body.String(), `role="alert"`) {
		t.Fatalf("unexpected error: %s", rec.Body.String())
	}
	got, _ := h.repo.GetByID(context.Background(), "pipe-1")
	var cfg map[string]any
	_ = json.Unmarshal(got.Nodes[0].Config, &cfg)
	if cfg["dsn"] != "old.sqlite" || cfg["driver"] != "sqlite3" || cfg["table"] != "users2" || cfg["connection_id"] != nil {
		t.Errorf("expected inline connection kept, got %v", cfg)
	}

	// Picking a saved connection replaces the inline one.
	move := url.Values{"type": {"db_sink"}, "connection_id": {"c-1"}, "driver": {"sqlite3"}, "dsn": {"old.sqlite"}, "table": {"users2"}, "columns": {"id"}}
	h.UpdateNode(httptest.NewRecorder(), postForm(t, http.MethodPut, "/pipelines/pipe-1/nodes/legacy_sink", move, nodePath))
	got, _ = h.repo.GetByID(context.Background(), "pipe-1")
	cfg = nil
	_ = json.Unmarshal(got.Nodes[0].Config, &cfg)
	if cfg["connection_id"] != "c-1" || cfg["dsn"] != nil || cfg["driver"] != nil {
		t.Errorf("expected saved connection to replace inline one, got %v", cfg)
	}
}

func TestHandler_GetSQLColumns_SavedConnection(t *testing.T) {
	h, _, cleanup := setupDAGTestHandler(t)
	defer cleanup()

	dbPath := filepath.Join(t.TempDir(), "src.sqlite")
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if _, err := db.Exec(`CREATE TABLE users (id INTEGER, email TEXT)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	db.Close()
	saveTestConnection(t, h, connection.Connection{ID: "c-1", Name: "Main", Driver: "sqlite3", DSN: dbPath})

	// SELECT * cannot be parsed, so the columns come from the saved connection.
	req := httptest.NewRequest(http.MethodGet, "/stages/sql-columns?connection_id=c-1&query="+url.QueryEscape("SELECT * FROM users"), nil)
	rec := httptest.NewRecorder()
	h.GetSQLColumns(rec, req)
	if !strings.Contains(rec.Body.String(), `value="id, email"`) {
		t.Errorf("expected columns detected through the saved connection, got: %s", rec.Body.String())
	}
}

func TestHandler_StageWithNetworkConnection(t *testing.T) {
	for driver, label := range map[string]string{
		"postgres":  "PostgreSQL",
		"mysql":     "MySQL",
		"sqlserver": "Microsoft SQL Server",
		"oracle":    "Oracle",
	} {
		t.Run(driver, func(t *testing.T) {
			h, _, cleanup := setupDAGTestHandler(t)
			defer cleanup()
			// Port 1 on localhost refuses connections, so nothing here reaches a server.
			saveTestConnection(t, h, connection.Connection{ID: "net", Name: "Warehouse", Driver: driver, Host: "127.0.0.1", Port: 1, Username: "etl", Password: "secret", Database: "dw"})
			pipePath := map[string]string{"id": "pipe-1"}

			req := httptest.NewRequest(http.MethodGet, "/pipelines/pipe-1/stages/new", nil)
			req.SetPathValue("id", "pipe-1")
			rec := httptest.NewRecorder()
			h.NewStageForm(rec, req)
			if want := `<option value="net">Warehouse (` + label + `)</option>`; !strings.Contains(rec.Body.String(), want) {
				t.Errorf("expected %q in the dropdown, got: %s", want, rec.Body.String())
			}

			for _, form := range []url.Values{
				{"id": {"src"}, "type": {"db_source"}, "connection_id": {"net"}, "query": {"SELECT id, name FROM users"}},
				{"id": {"dst"}, "type": {"db_sink"}, "connection_id": {"net"}, "table": {"users_out"}, "columns": {"id, name"}},
			} {
				rec := httptest.NewRecorder()
				h.AddNode(rec, postForm(t, http.MethodPost, "/pipelines/pipe-1/nodes", form, pipePath))
				if strings.Contains(rec.Body.String(), `role="alert"`) {
					t.Errorf("unexpected error adding %s: %s", form.Get("id"), rec.Body.String())
				}
				if !strings.Contains(rec.Body.String(), `data-node-id="`+form.Get("id")+`"`) {
					t.Errorf("expected stage %s on the canvas", form.Get("id"))
				}
			}

			// Column detection against an unreachable database fails quietly.
			start := time.Now()
			rec = httptest.NewRecorder()
			h.GetSQLColumns(rec, httptest.NewRequest(http.MethodGet, "/stages/sql-columns?connection_id=net&query="+url.QueryEscape("SELECT * FROM users"), nil))
			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `name="columns" value=""`) {
				t.Errorf("expected empty columns input, got %d: %s", rec.Code, rec.Body.String())
			}
			if elapsed := time.Since(start); elapsed > 5*time.Second {
				t.Errorf("column detection took %v; expected it to give up quickly", elapsed)
			}
		})
	}
}
