# Static Asset Versioning (Cache Busting)

## Overview
Browsers could keep using an old `styles.css` / `dag.js` after they changed, because static files are served without a `Cache-Control` header and browsers cache them heuristically. Static asset URLs now carry a version query string (`/static/css/styles.css?v=...`) so a changed file always gets a new URL.

## Changes

### 1. New `web/assets` package
- **`web/assets/assets.go`**:
  - `assets.URL(name)` returns `/static/<name>?v=<version>`.
  - The version is the file's modification time, so saving a file changes its URL immediately with no server restart.
  - Falls back to the server start time if the file cannot be read.
  - `assets.Dir` (`web/static`) and `assets.URLPrefix` (`/static/`) are the single source for where static files live.

### 2. Templates & Server
- **`web/layouts/base.templ`**: `styles.css` and `htmx.min.js` use `assets.URL(...)`.
- **`web/pages/pipeline_dag.templ`**: `dag.js` uses `assets.URL(...)`.
- **`internal/server/server.go`**: The `/static/` file server uses `assets.URLPrefix` and `assets.Dir`.

New static references in templates should use `assets.URL("<path under web/static>")` instead of a hard-coded `/static/...` path.

### 3. Unit Tests
- `web/assets/assets_test.go`: URL is stable while a file is unchanged and changes after it is modified, leading slash is ignored, missing file falls back to the startup version.
- `web/pages/pipeline_dag_test.go`: Asserts the rendered page uses versioned URLs for `styles.css`, `htmx.min.js` and `dag.js`.
