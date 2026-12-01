# Driver Dropdown for DB Stages

## Overview
Resolves #6 (part of #5). In the db_source and db_sink stage forms (Add and Edit), the free-text **Driver** input is now a dropdown: **SQLite3, PostgreSQL, Microsoft SQL Server, MySQL, Oracle**. Changing the driver re-renders only the connection fields for that driver, so the other form values (stage ID, query, table, columns) are kept. For now every driver uses the existing DSN text input; the sqlite3 file picker is deferred, and host/port/username/password/database inputs arrive with the per-driver tickets (#7–#10).

Only `sqlite3` is registered as a Go driver at this point. A stage using another driver can be saved, but running it fails with "unknown driver" until its ticket lands.

## Changes

### 1. Stage Package
- **`internal/stage/db.go`**:
  - Added `DefaultDriver` (`sqlite3`), `DriverOption`, `SupportedDrivers` and `IsSupportedDriver`. The stored value is the `database/sql` driver name (`sqlite3`, `postgres`, `sqlserver`, `mysql`, `oracle`); the label is display-only.
  - `NewDBSourceStage` / `NewDBSinkStage` reject unsupported drivers with `ErrInvalidConfig`. An empty driver still defaults to `sqlite3`, so stages saved before this change keep working.

### 2. Frontend Templates
- **`web/components/stage_config.templ`**:
  - Added `DriverSelect`: the dropdown built from `stage.SupportedDrivers`. An empty saved driver preselects SQLite3. On change it `hx-get`s `/stages/connection-fields` (including the form, so the typed DSN is carried over) into `#cfg-connection-fields`.
  - Added `ConnectionFields(driver, vals)`: the per-driver connection inputs. It currently renders the DSN input for every driver and is the extension point for #7–#10.
  - db_source and db_sink use `DriverSelect` + `ConnectionFields` instead of the driver/DSN text inputs.

### 3. Backend Handlers & Routes
- **`internal/pipeline/dag_handler.go`**:
  - Added `GetConnectionFields` (`GET /stages/connection-fields?driver=…&dsn=…`).
  - `buildStageConfigFromForm` rejects an unknown driver with "Unsupported driver: …", so Add/Edit re-show the form with the error and the typed values.
- **`internal/server/server.go`**: Registered `GET /stages/connection-fields`.

### 4. Unit Tests
- `internal/stage/db_test.go`: `TestDBStages_Driver` (empty driver defaults to sqlite3, unsupported driver rejected, every supported driver accepted).
- `web/components/stage_config_test.go`: `TestDriverSelect_Render` (five options, sqlite3 preselected for empty driver, saved driver preselected), `TestConnectionFields_Render`, `TestStageConfigFields_DBStagesUseDriverSelect`.
- `internal/pipeline/dag_handler_test.go`: `TestHandler_GetConnectionFields`, `TestHandler_UnsupportedDriver_KeepsFormOpen` (Add and Update), `TestHandler_GetNode_LegacyEmptyDriverPrefillsSQLite`.
