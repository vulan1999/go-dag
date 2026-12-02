# MySQL, SQL Server and Oracle Connections

## Overview
Resolves #8, #9 and #10 (part of #5). Choosing **MySQL**, **Microsoft SQL Server** or **Oracle** in the connection form shows the same Host, Port, Username, Password and Database inputs as PostgreSQL (#7). db_source and db_sink stages using these connections read from and write to the database, and SQL column detection works against them. For Oracle the Database input is labelled **Service name**.

All three drivers are pure Go, so no database client needs to be installed. The password is still stored in plain text; it will be encrypted in a later issue.

## Changes

### 1. Dependencies
| Driver | Go module | database/sql name |
|---|---|---|
| MySQL | `github.com/go-sql-driver/mysql` v1.11.0 | `mysql` |
| Microsoft SQL Server | `github.com/microsoft/go-mssqldb` v1.12.0 | `sqlserver` |
| Oracle | `github.com/sijms/go-ora/v2` v2.9.0 | `oracle` |

They are imported in `internal/connection/model.go`, next to pgx and go-sqlite3.

### 2. Connection Model (`internal/connection/model.go`)
- `mysql`, `sqlserver` and `oracle` were added to `networkDrivers`. Their default ports are 3306, 1433 and 1521.
- `DataSourceName` builds each driver's connection string with escaping:
  - **SQL Server**: `sqlserver://user:password@host:port?database=db`, built with `net/url`.
  - **Oracle**: `oracle://user:password@host:port/service`, built with `net/url`.
  - **MySQL**: `user:password@tcp(host:port)/db`, built with the driver's `mysql.Config.FormatDSN`.
- `Open` passes a `mysql.Config` straight to the MySQL driver through `mysql.NewConnector`. The MySQL connection-string format can't hold a `:` in the username, so this avoids it entirely.
- TLS settings are left at each driver's default. A SQL Server that forces encryption with a self-signed certificate may refuse the connection; an option for that can be added later.

### 3. Connection Form
- `ConnectionFormValues.NetworkFields` decides whether the form shows the network inputs or the DSN input.
  - The handler sets it with `UsesNetworkFields`, so the driver list lives only in the connection package.
  - It replaces the hard-coded `case "postgres"` in `ConnectionFields`.
- For Oracle the Database input is labelled "Service name".

### 4. Stage Package
- **Placeholders** (`placeholder`): `?` for SQLite and MySQL, `$1` for PostgreSQL, `@p1` for SQL Server, `:1` for Oracle.
- **Column detection** (`emptyResultQuery` in `sql_parse.go`) runs a query that returns columns but no rows:
  - SQLite, PostgreSQL and MySQL: `SELECT * FROM (q) AS q LIMIT 0`
  - SQL Server: `SELECT TOP 0 * FROM (q) AS q`
  - Oracle: `SELECT * FROM (q) q WHERE 1 = 0`. Oracle has no `LIMIT` and doesn't allow `AS` before a table alias.
- **Query trimming**: db_source drops surrounding whitespace and trailing semicolons from the query before running it (`trimQuery`). The Oracle driver rejects a trailing `;`.
- **Oracle column names**: Oracle returns unquoted column names in upper case (`ID`, `FULL_NAME`). Detected columns and record keys therefore come back in upper case, and db_sink columns for Oracle pipelines should use the same names. They are not lower-cased.

### 5. Unit Tests
- **`internal/connection/model_test.go`**:
  - `TestNetworkDrivers` covers, for each network driver:
    - the database/sql driver name and default port
    - the target never showing the password
    - `Normalize` and validation
    - the driver being registered
  - `TestMySQL_DataSourceName`, `TestSQLServer_DataSourceName` and `TestOracle_DataSourceName` parse the connection string back with each driver's own parser. The values include special characters and an IPv6 host.
- **`internal/connection/handler_test.go`**: `TestHandler_MySQLSQLServerOracle` covers:
  - the fields swap with the default port
  - the Service name label
  - validation
  - saving without a DSN
  - the list hiding the password
  - Edit prefill
- **`web/components/connections_test.go`**: the `NetworkFields` flag and the Oracle label.
- **`internal/stage/db_test.go`**:
  - `TestInsertStatement` covers every driver.
  - `TestEmptyResultQuery`, `TestTrimQuery` and `TestDBSource_TrailingSemicolon` were added.
  - The PostgreSQL integration test is now a shared helper (`runIntegration`). `TestMySQL_Integration`, `TestSQLServer_Integration` and `TestOracle_Integration` use it.
  - Each integration test is skipped unless its environment variable is set to `scheme://user:pass@host:port/database`. For Oracle the path is the service name. The variables are `GODAG_TEST_POSTGRES_URL`, `GODAG_TEST_MYSQL_URL`, `GODAG_TEST_SQLSERVER_URL` and `GODAG_TEST_ORACLE_URL`.
  - The tests create and drop their own uniquely named tables.
- **`internal/pipeline/dag_handler_test.go`**: `TestHandler_StageWithNetworkConnection` replaces the PostgreSQL-only test. For each network driver it checks:
  - the dropdown label
  - adding db_source and db_sink stages
  - column detection against an unreachable host failing quickly and quietly
