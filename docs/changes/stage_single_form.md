# Single Stage Form & Selected Stage Highlight

## Overview
Resolves #3 (part of #1). Clicking a stage on the Workflow Canvas shows **only that stage's** Edit Stage form. The stage panel (`#node-inspector`) holds at most one form, so opening a stage replaces the Add Stage form or another stage's form. The stage being edited is highlighted on the canvas. The Connect Stages card stays visible.

## Changes

### 1. Frontend Templates, Scripts & Styles
- **`web/components/stage_config.templ`**:
  - `NodeEditCard` now carries `data-selected-node="{nodeId}"` so the canvas knows which stage is being edited.
  - Cancel on both `NodeAddCard` and `NodeEditCard` calls `closeNodeInspector()` (falls back to clearing the panel if `dag.js` is not loaded).
- **`web/static/js/dag.js`**:
  - Added `syncSelectedNode()`, run after every HTMX swap and on page load. It toggles `.dag-node-selected` and `aria-current="true"` on the stage matching the open Edit Stage form, and clears it otherwise.
  - Added `window.closeNodeInspector()` to empty the stage panel and clear the highlight.
- **`web/static/css/styles.css`**: Added `.dag-node.dag-node-selected` highlight.

### 2. Backend Handlers
- **`internal/pipeline/dag_handler.go`**:
  - `UpdateNode` validation errors now re-render the workspace with this stage's `NodeEditCard` kept open, showing the error and the submitted values. The stage stays highlighted.
  - Successful Save or Remove re-renders the workspace with the stage panel closed and no stage highlighted.

### 3. Unit Tests
- `web/components/stage_config_test.go`: `NodeEditCard` renders `data-selected-node` and the Cancel hook; `NodeAddCard` does not mark a stage as selected.
- `internal/pipeline/dag_handler_test.go`: `TestHandler_UpdateNode_StagePanel` (GetNode marks selection, failed update keeps exactly one edit form open, successful save closes the panel).
