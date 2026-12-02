# PostgreSQL Connection

## Overview
Resolves #7 (part of #5). Choosing **PostgreSQL** in the connection form (Connections page) shows **Host, Port, Username, Password, Database** instead of the DSN input. A db_source or db_sink stage using a saved PostgreSQL connection can read from and write to PostgreSQL. This introduces the network connection fields that MySQL, SQL Server and Oracle (#8–#10) will reuse.

The password is stored in plain text for now; it will be encrypted in a later issue.

## Changes

### 1. Dependencies
- Added `github.com/jackc/pgx/v5` (v5.13.0). Its `stdlib` package registers the `pgx` database/sql driver. The import lives in `internal/connection/model.go`, next to the go-sqlite3 import, so any code that opens a connection has the drivers registered.

### 2. Connection Model (`internal/connection/model.go`)
- `DriverOption.DefaultPort`: PostgreSQL 5432, SQL Server 1433, MySQL 3306, Oracle 1521. Exposed through `DefaultPort(driver)`.
- `UsesNetworkFields(driver)` is true for `postgres`. #8–#10 add their drivers to `networkDrivers`.
- `Normalize` clears the fields the driver does not use: the DSN for network drivers, and host/port/username/password/database for sqlite3. The password is kept exactly as typed.
- `Validate`: network drivers need Host, a Port in 1–65535, Username and Database. The password is optional.
- `SQLDriverName` maps `postgres` to `pgx` (`sqlDriverNames`).
- `DataSourceName` builds `postgres://user:password@host:port/database` with `net/url`, so special characters in the username, password and database are escaped. IPv6 hosts are bracketed. No `sslmode` is set, so pgx's default (`prefer`) applies.
- `Target` shows `host:port/database` for network drivers. It never includes the password.

### 3. Connection Form
- **`web/components/connections.templ`**: `ConnectionFields` has a `postgres` case with Host, Port (`type="number"`, 1–65535), Username, Password (`type="password"`, `autocomplete="new-password"` so the browser doesn't fill in a saved login) and Database.
- **`internal/connection/handler.go`**: the form prefills the driver's default port when Port is empty, both when switching driver and when re-showing the form. Errors such as "Host is required", "Port must be a number between 1 and 65535" and "Database is required" re-show the form with the typed values.

### 4. Stage Package
- **`internal/stage/db.go`**: db_sink builds its INSERT with `insertStatement(driver, table, columns)`. Placeholders are `$1, $2, …` for PostgreSQL and `?` otherwise (`placeholder(driver, n)`).
- Column detection already uses the saved connection, aliases the subquery (`AS q`) and gives up after 3 seconds (#11). This works against PostgreSQL too.

### 5. Unit Tests
- `internal/connection/model_test.go`:
  - `Normalize` per driver
  - PostgreSQL validation cases
  - `TestPostgres_DataSourceName`: plain, no password, special characters, IPv6
  - a round trip through `url.Parse`
  - driver name, target, default ports, and that the pgx driver is registered
- `internal/connection/handler_test.go`: `TestHandler_Postgres` covers:
  - the fields swap with the default port, keeping typed values
  - validation errors
  - saving without a DSN, with no password in the list
  - Edit prefill
  - switching back to sqlite3
- `web/components/connections_test.go`: PostgreSQL inputs in `TestConnectionFields_Render`.
- `internal/stage/db_test.go`: `TestInsertStatement`, and **`TestPostgres_Integration`**: an optional source → sink round trip plus column detection against a real PostgreSQL. It is skipped unless `GODAG_TEST_POSTGRES_URL` is set (e.g. `postgres://user:pass@localhost:5432/db`). It creates and drops its own uniquely named tables.
- `internal/pipeline/dag_handler_test.go`: `TestHandler_StageWithPostgresConnection` covers the dropdown label, adding db_source and db_sink stages with a PostgreSQL connection, and column detection against an unreachable host failing quickly and quietly.
