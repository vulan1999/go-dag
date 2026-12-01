# Saved Connections

## Overview
Resolves #11 (part of #5). Database connections are now saved records that db_source and db_sink stages reuse. A **Connections** page (`/connections`, linked in the main nav) lists, adds, edits and deletes named connections. In the stage forms, the Driver dropdown and DSN input from #6 are replaced by a **Connection** dropdown of saved connections, and the stage config stores only `connection_id`.

The Driver dropdown and connection fields moved to the connection form. Every driver still connects with a DSN; only sqlite3 is registered as a Go driver. Host/port/username/password/database inputs arrive with #7–#10. The `connections` table already has columns for them.

Stages saved before this change (inline `driver` + `dsn`) keep working.

## Changes

### 1. Connection Package (new: `internal/connection`)
- **`model.go`**: `Connection` (ID, Name, Driver, DSN, Host, Port, Username, Password, Database). Methods:
  - `Normalize`
  - `Validate` checks the driver and DSN
  - `ValidateSaved` also requires a name
  - `SQLDriverName`, `DataSourceName`, `Target` (password-free description for the list) and `Open`

  The supported driver list (`SupportedDrivers`, `IsSupportedDriver`, `DriverLabel`, `DefaultDriver`) moved here from the stage package. The password is stored in plain text for now; it will be encrypted in a later issue.
- **`repository.go`**: `Repository` with `SQLiteRepository` and a `connections` table, created at startup. Connection names are unique, ignoring case (`ErrNameTaken`), and the list is sorted by name.
- **`handler.go`**: the Connections page and its HTMX endpoints:

  | Route | Purpose |
  |---|---|
  | `GET /connections` | Connections page |
  | `GET /connections/new` | Empty Add Connection form into `#connection-panel` |
  | `GET /connections/fields` | Connection inputs for the selected driver (keeps typed values) |
  | `POST /connections` | Create |
  | `GET /connections/{id}` | Edit Connection form |
  | `PUT /connections/{id}` | Update |
  | `DELETE /connections/{id}` | Delete; blocked while a pipeline stage uses the connection |

  Validation errors (missing name or DSN, unsupported driver, bad port, duplicate name) re-render `#connections-workspace` with the form kept open, showing the error and the typed values. The list never shows passwords.

### 2. Stage Package
- `DBSourceConfig` / `DBSinkConfig` gained `connection_id`. `driver` / `dsn` remain for legacy inline connections. A saved connection takes precedence over inline fields.
- `NewDefaultRegistry(opts...)` accepts `WithConnectionResolver(fn)` so DB stages can look up saved connections. An unknown connection ID, or an ID with no resolver, is rejected with `ErrInvalidConfig`.
- DB stages open the database through `connection.Connection.Open()`.
- `IntrospectQueryColumns(ctx, conn, query)` now takes a connection and has a 3-second timeout. The subquery is aliased (`AS q`) for databases that require it.

### 3. Pipeline Package
- `NewHandler(repo, conns)` receives the connections repository.
- Stage forms list saved connections (`withConnectionOptions`). Add, Update and column detection resolve `connection_id` through the repository.
- Form error messages:
  - "Unknown connection: …" when the ID doesn't exist
  - "Connection is required" when no connection is chosen
  - "Unsupported driver: …" (legacy inline only)
- Added `PipelinesUsingConnection(ctx, repo, id)`, used to block deleting a connection that is in use.
- Removed `GET /stages/connection-fields` (replaced by `GET /connections/fields`).

### 4. Frontend
- **`web/components/connections.templ`** (new): `DriverSelect`, `ConnectionFields`, `ConnectionFormCard`, `ConnectionsWorkspace`.
- **`web/components/stage_config.templ`**: `ConnectionSelect` replaces Driver + DSN in db_source / db_sink. It has a "Manage connections" link (opens in a new tab) and an empty-state hint. A legacy stage shows a preselected "Legacy: driver · dsn" option (`__legacy__`) with hidden `driver` / `dsn` inputs, so saving keeps the inline connection until a saved one is chosen.
- **`web/pages/connections.templ`** (new) and a **Connections** link in `web/layouts/base.templ`.

### 5. Server
- `cmd/server/main.go` creates the connection repository on the same database.
- `server.New(addr, pipelineRepo, connectionRepo)` registers the connection routes and wires the usage check.

### 6. Unit Tests
- `internal/connection`: `model_test.go`, `repository_test.go`, `handler_test.go`. They cover the page, forms, create/update, validation, delete-blocked-while-used and 404s.
- `internal/stage`: `TestDBStages_LegacyInlineConnection`, `TestDBStages_SavedConnection`. `TestIntrospectQueryColumns` was updated.
- `internal/pipeline`:
  - `TestHandler_StageWithSavedConnection`
  - `TestHandler_StageConnectionValidation`
  - `TestHandler_LegacyStageKeepsInlineConnection`
  - `TestHandler_GetSQLColumns_SavedConnection`
  - `TestHandler_GetNode_LegacyInlineConnection`
  - `TestPipelinesUsingConnection`
- `web/components`: `connections_test.go`, `TestConnectionSelect_Render`, `TestStageConfigFields_DBStagesUseConnectionSelect`.
- `web/pages/connections_test.go`.
