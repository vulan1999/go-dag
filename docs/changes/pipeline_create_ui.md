# Hide Node JSON & Dedicated Pipeline Create Page

## Overview
Removed raw node JSON from the DAG UI, simplified `/pipelines` to show only the pipeline list and a Create button, and made `/pipelines/new` share the exact same layout as the DAG detail page.

## Changes

### 1. Frontend Templates & Styles
- **`web/components/dag_canvas.templ`**:
  - Removed `<pre class="dag-node-config">{ node.ConfigJSON }</pre>` from `.dag-node` cards.
  - Added create-mode support (`view.PipelineID == ""`) disabling stage/edge actions until the pipeline is created.
- **`web/components/pipeline.templ`**:
  - Updated `PipelineRow` `Edit` action to link directly to `/pipelines/{id}/dag`.
- **`web/pages/pipelines.templ`**:
  - Removed the inline JSON create form; kept only the pipeline list table and a **Create Pipeline** button linking to `/pipelines/new`.
- **`web/pages/pipeline_dag.templ`**:
  - Added create mode (`view.PipelineID == ""`) rendering the pipeline name form (`POST /pipelines`) above the `DAGWorkspace` layout.
- **`web/static/css/styles.css`**: Added `.page-header`, `.dag-create-form`, and `.fieldset-plain` styles.

### 2. Backend Handlers & Routes
- **`internal/pipeline/dag_handler.go`**: Added `NewPage` (`GET /pipelines/new`).
- **`internal/pipeline/handler.go`**: Updated `Create` to redirect (`303 See Other`) standard HTML form submissions to `/pipelines/{id}/dag`.
- **`internal/server/server.go`**: Registered `GET /pipelines/new`.

### 3. Unit Tests
- Updated `web/components/pipeline_test.go`, `web/pages/pipelines_test.go`, `web/pages/pipeline_dag_test.go`, and `internal/pipeline/dag_handler_test.go`.
