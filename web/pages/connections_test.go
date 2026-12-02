package pages

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/vulan1999/go-dag/web/components"
)

func TestConnectionsPage_Render(t *testing.T) {
	conns := []components.ConnectionView{{ID: "c-1", Name: "Main", DriverLabel: "SQLite3", Target: "a.sqlite"}}

	var buf bytes.Buffer
	if err := Connections(conns).Render(context.Background(), &buf); err != nil {
		t.Fatalf("failed to render Connections page: %v", err)
	}

	html := buf.String()
	for _, want := range []string{"<title>Connections</title>", "<h1>Connections</h1>", `id="connections-workspace"`, "Main", `href="/connections"`, "/static/css/styles.css"} {
		if !strings.Contains(html, want) {
			t.Errorf("expected rendered page to contain %q", want)
		}
	}
}
