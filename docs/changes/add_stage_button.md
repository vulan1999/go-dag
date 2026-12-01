# "Add Stage" Button on the Workflow Canvas

## Overview
Resolves #2 (part of #1). The Add Stage form is no longer always visible below the canvas. An **"+ Add Stage"** button in the Workflow Canvas card header opens the form on demand in the stage panel (`#node-inspector`), the same panel used by the Edit Stage form.

## Changes

### 1. Frontend Templates & Styles
- **`web/components/dag_canvas.templ`**:
  - Added a `.card-header` to the Workflow Canvas card with the `#add-stage-btn` button (`hx-get="/pipelines/{id}/stages/new"` → `#node-inspector`).
  - The button is disabled (and sends no request) when the pipeline has not been created yet; the canvas shows "Create the pipeline above to start adding stages." instead.
  - Removed the always-visible Add Stage card from `.dag-controls`; the Connect Stages card is unchanged.
  - Added `DAGView.Inspector` (`templ.Component`) so the workspace can be re-rendered with a form already open in the stage panel.
- **`web/components/stage_config.templ`**:
  - Added `NodeAddCard` (Stage ID, Stage Type, type-specific config fields, **Add Stage** and **Cancel**). It accepts pre-filled values and an error message.
- **`web/static/css/styles.css`**: Added `.card-header`.

### 2. Backend Handlers & Routes
- **`internal/pipeline/dag_handler.go`**:
  - Added `NewStageForm` (`GET /pipelines/{id}/stages/new`) to render an empty `NodeAddCard`.
  - `AddNode` validation errors (missing ID/type, invalid config, duplicate ID) now re-render the workspace with `NodeAddCard` kept open, showing the error and the values the user typed (`stageConfigValuesFromForm`).
  - A successful add re-renders the workspace with the stage panel closed.
- **`internal/server/server.go`**: Registered `GET /pipelines/{id}/stages/new`. It lives under `/stages/` so it can never clash with a stage whose ID is `new`.

### 3. Unit Tests
- `web/components/dag_canvas_test.go`: Button rendered, Add Stage form hidden by default, button disabled without a pipeline, `Inspector` rendered into the stage panel.
- `web/components/stage_config_test.go`: `NodeAddCard` empty and with error/pre-filled values.
- `internal/pipeline/dag_handler_test.go`: `TestHandler_NewStageForm`, `TestHandler_AddNode_StagePanel` (error keeps form open with values, success closes panel, duplicate ID error inside form).
