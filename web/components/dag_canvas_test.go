package components

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestDAGWorkspace_Render(t *testing.T) {
	view := DAGView{
		PipelineID:   "p-1",
		PipelineName: "Test DAG",
		Valid:        true,
		Nodes: []DAGNodeView{
			{ID: "extract", Type: "source", ConfigJSON: "{}"},
			{ID: "load", Type: "sink", ConfigJSON: "{}"},
		},
		Waves: [][]DAGNodeView{
			{{ID: "extract", Type: "source", ConfigJSON: "{}"}},
			{{ID: "load", Type: "sink", ConfigJSON: "{}"}},
		},
		Edges: []DAGEdgeView{
			{From: "extract", To: "load"},
		},
	}

	var buf bytes.Buffer
	if err := DAGWorkspace(view, "").Render(context.Background(), &buf); err != nil {
		t.Fatalf("failed to render DAGWorkspace: %v", err)
	}

	html := buf.String()
	for _, want := range []string{
		`id="dag-workspace"`,
		"Valid DAG",
		`data-node-id="extract"`,
		`data-node-id="load"`,
		`id="add-stage-btn"`,
		`hx-get="/pipelines/p-1/stages/new"`,
		`hx-target="#node-inspector"`,
		`id="node-inspector"`,
		"Connect Stages",
		`hx-post="/pipelines/p-1/edges"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("expected rendered HTML to contain %q", want)
		}
	}

	// The Add Stage form is only shown on demand, not by default.
	for _, notWant := range []string{`id="node-add-card"`, `hx-post="/pipelines/p-1/nodes"`} {
		if strings.Contains(html, notWant) {
			t.Errorf("expected Add Stage form to be hidden by default, found %q", notWant)
		}
	}
}

func TestDAGWorkspace_AddStageButtonDisabledWithoutPipeline(t *testing.T) {
	var buf bytes.Buffer
	if err := DAGWorkspace(DAGView{Valid: true}, "").Render(context.Background(), &buf); err != nil {
		t.Fatalf("failed to render DAGWorkspace: %v", err)
	}
	html := buf.String()

	start := strings.Index(html, `id="add-stage-btn"`)
	if start == -1 {
		t.Fatalf("expected Add Stage button to render")
	}
	end := strings.Index(html[start:], ">")
	button := html[start : start+end]
	if !strings.Contains(button, "disabled") {
		t.Errorf("expected Add Stage button to be disabled without a pipeline, got %q", button)
	}
	if strings.Contains(button, "hx-get") {
		t.Errorf("expected disabled Add Stage button not to request a form, got %q", button)
	}
	if !strings.Contains(html, "Create the pipeline above to start adding stages.") {
		t.Errorf("expected create-pipeline hint")
	}
}

func TestDAGWorkspace_RendersInspector(t *testing.T) {
	view := DAGView{
		PipelineID: "p-1",
		Valid:      true,
		Inspector:  NodeAddCard("p-1", "extract", "db_source", StageConfigValues{}, nil, "Stage ID already exists: extract"),
	}

	var buf bytes.Buffer
	if err := DAGWorkspace(view, "").Render(context.Background(), &buf); err != nil {
		t.Fatalf("failed to render DAGWorkspace: %v", err)
	}
	html := buf.String()

	inspector := html[strings.Index(html, `id="node-inspector"`):]
	for _, want := range []string{`id="node-add-card"`, "Stage ID already exists: extract", `value="extract"`} {
		if !strings.Contains(inspector, want) {
			t.Errorf("expected stage panel to contain %q", want)
		}
	}
}
