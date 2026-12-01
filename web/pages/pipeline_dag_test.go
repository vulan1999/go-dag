package pages

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/vulan1999/go-dag/web/components"
)

func TestPipelineDAG_Render(t *testing.T) {
	view := components.DAGView{
		PipelineID:   "p-1",
		PipelineName: "Daily ETL",
		Valid:        true,
	}

	var buf bytes.Buffer
	if err := PipelineDAG(view).Render(context.Background(), &buf); err != nil {
		t.Fatalf("failed to render PipelineDAG: %v", err)
	}

	html := buf.String()
	for _, want := range []string{"Daily ETL", "ID: p-1", `/static/js/dag.js?v=`, `/static/js/htmx.min.js?v=`, `/static/css/styles.css?v=`} {
		if !strings.Contains(html, want) {
			t.Errorf("expected rendered HTML to contain %q", want)
		}
	}

	// Create mode (PipelineID == "")
	var createBuf bytes.Buffer
	if err := PipelineDAG(components.DAGView{Valid: true}).Render(context.Background(), &createBuf); err != nil {
		t.Fatalf("failed to render create PipelineDAG: %v", err)
	}
	createHTML := createBuf.String()
	for _, want := range []string{"Create Pipeline", `action="/pipelines"`, `id="dag-workspace"`} {
		if !strings.Contains(createHTML, want) {
			t.Errorf("expected create mode HTML to contain %q", want)
		}
	}
}
