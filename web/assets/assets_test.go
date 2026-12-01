package assets

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func useTempDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	old := Dir
	Dir = dir
	t.Cleanup(func() { Dir = old })
	return dir
}

func writeFile(t *testing.T, dir, name string, modTime time.Time) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("body{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, modTime, modTime); err != nil {
		t.Fatal(err)
	}
}

func TestURL_ChangesWhenFileChanges(t *testing.T) {
	dir := useTempDir(t)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	writeFile(t, dir, "css/styles.css", base)

	first := URL("css/styles.css")
	if !strings.HasPrefix(first, "/static/css/styles.css?v=") {
		t.Fatalf("unexpected URL %q", first)
	}
	if URL("css/styles.css") != first {
		t.Errorf("expected URL to be stable while the file is unchanged")
	}

	writeFile(t, dir, "css/styles.css", base.Add(time.Second))
	if second := URL("css/styles.css"); second == first {
		t.Errorf("expected URL to change after the file changed, still %q", second)
	}
}

func TestURL_LeadingSlash(t *testing.T) {
	dir := useTempDir(t)
	writeFile(t, dir, "js/dag.js", time.Now())

	if got, want := URL("/js/dag.js"), URL("js/dag.js"); got != want {
		t.Errorf("expected leading slash to be ignored: %q != %q", got, want)
	}
}

func TestURL_MissingFileFallsBackToStartupVersion(t *testing.T) {
	useTempDir(t)

	got := URL("js/missing.js")
	if want := "/static/js/missing.js?v=" + startupVersion; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
