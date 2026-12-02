# Go DAG

A lightweight data-pipeline builder inspired by IBM IIS DataStage, kept as simple as possible. Pipelines are drawn as a DAG of stages in the browser and stored in SQLite.

Built with Go (`net/http`), [templ](https://templ.guide) and [HTMX](https://htmx.org).

## Features

- Create, edit and delete pipelines
- Visual DAG canvas: add / edit / delete nodes and connect them with edges
- Saved database connections reusable by DB stages
- SQL column autofill for DB source stages

### Stage types

| Type | Description |
|------|-------------|
| `source` | Inline JSON records |
| `filter` | Keep records by field (`eq`, `neq`, `exists`) |
| `transform` | Rename / set fields |
| `sink` | Write records as JSON |
| `db_source` | Read rows from a database query |
| `db_sink` | Write records to a database table |

### Supported database drivers

SQLite3, PostgreSQL, Microsoft SQL Server, MySQL, Oracle.

## Download

Prebuilt binaries for Linux (amd64), macOS (arm64) and Windows (amd64) are attached to each [GitHub Release](https://github.com/vulan1999/go-dag/releases).

1. Download and extract the archive for your OS.
2. Run the binary **from inside the extracted folder** (it serves `web/static` relative to the working directory):

```sh
cd go-dag-<version>-<os>-<arch>
./go-dag          # go-dag.exe on Windows
```

3. Open http://localhost:8080

## Build from source

### Prerequisites

- Go 1.26+
- A C compiler (CGO is required by `go-sqlite3`)
- [templ CLI](https://templ.guide/quick-start/installation) — only if you edit `.templ` files

### Run

```sh
make generate   # templ generate (after editing .templ files)
make start      # go run cmd/server/main.go
```

### Test

```sh
go test ./...
```

API requests for [Bruno](https://www.usebruno.com) are in `docs/test/APIs`.

## Configuration

Set via environment variables or a `.env` file in the working directory.

| Variable | Default | Description |
|----------|---------|-------------|
| `PORT` | `8080` | HTTP port |
| `DB_PATH` | `flow.db` | SQLite file storing pipelines and connections |
| `SERVER_CANCLE_TIMEOUT` | `20` | Graceful shutdown timeout (seconds) |

## Routes

| Method | Path | Description |
|--------|------|-------------|
| GET | `/` | Home |
| GET | `/health` | Health check |
| GET, POST | `/pipelines` | List / create pipelines |
| GET | `/pipelines/new` | New pipeline form |
| GET, PUT, DELETE | `/pipelines/{id}` | Get / update / delete pipeline |
| GET | `/pipelines/{id}/dag` | DAG canvas |
| GET | `/pipelines/{id}/stages/new` | New stage form |
| GET | `/pipelines/{id}/stages/config-fields` | Stage config fields |
| GET | `/stages/sql-columns` | Columns of a SQL query |
| POST | `/pipelines/{id}/nodes` | Add node |
| GET, PUT, DELETE | `/pipelines/{id}/nodes/{nodeId}` | Get / update / delete node |
| POST, DELETE | `/pipelines/{id}/edges` | Add / delete edge |
| GET, POST | `/connections` | Connections page / create |
| GET | `/connections/new` | New connection form |
| GET | `/connections/fields` | Driver-specific fields |
| GET, PUT, DELETE | `/connections/{id}` | Edit / update / delete connection |

## Project structure

```
cmd/server           server startup
internal/server      routing and server configuration
internal/pipeline    pipeline model, repository and handlers
internal/dag         DAG structure and implementation
internal/stage       stage types and registry
internal/connection  saved database connections
internal/executor    workflow execution
web/layouts          page layouts
web/pages            pages
web/components       reusable components
web/assets           static asset URL versioning
web/static           CSS and JS
docs/changes         change log per feature
docs/test/APIs       Bruno API collection
```

## Releasing

Push a version tag; GitHub Actions builds the binaries and publishes a Release:

```sh
git tag v0.1.0
git push origin v0.1.0
```
