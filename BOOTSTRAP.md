# BOOTSTRAP.md

This file is read by the `bootstrap-go-service` Claude Code skill (and is
useful for any human bootstrapping a new project from this template). It is
**not** copied into the new project — it lives only in the template repo.

If you are an LLM running the bootstrap: you have already cloned this repo to
a temp location and copied its contents (minus `.git` and this file) into the
target directory. The user has already answered the clarifying questions
(project name, binary name, module path, API style, database, queue, license,
VCS). Now follow the steps below in order. Each step lists *what to change*
and *every
place it appears* so you do not need to re-discover the structure.

If the user's choice is not covered below (e.g. a queue technology), say so
explicitly and offer to drop in a TODO marker rather than fabricating an
integration.

---

## 0. Inputs you should already have

| Variable | Example | Notes |
|---|---|---|
| `PROJECT_NAME` | `Widgets` | Human-readable, used in README/title |
| `BINARY` | `widgets` | lowercase slug; replaces `bookstore` |
| `MODULE` | `github.com/acme/widgets` | replaces `github.com/aranw/example-project-structure` |
| `API` | `openapi` \| `connect` \| `both` \| `none` | See §3 |
| `DB` | `postgres` \| `sqlite` \| `none` | See §4 |
| `QUEUE` | `none` (only option today) | See §5 |
| `LICENSE` | `MIT` \| `Apache-2.0` \| `none` \| `keep` | See §7 |
| `VCS` | `git` \| `jj` \| `none` | Skill handles this in its own phase |

---

## 1. Architecture, in one screen

You don't need to re-read every doc, but you must understand these load-bearing
choices before editing — they explain why some files exist and others don't:

- **Package-by-feature, not by layer.** `internal/books/` holds the HTTP
  handler for the books domain; `internal/database/books/` holds its
  data-access `Service`. There is no top-level `handlers/` or `repositories/`.
- **Transport-agnostic wiring lives in `internal/cmd/server/runner.go`.** It's
  the only place that knows about both transports (ConnectRPC + REST) and the
  database. Adding a new domain means: add files under `internal/<name>/`
  and `internal/database/<entity>/`, then wire them in `runner.go`. (Note:
  `internal/<name>/` is broader than just entities — drivers, batchers, and
  pure-logic packages live there too. See `docs/layout.md` for the shapes.)
- **Schemas are the source of truth.** `api/health/v1/health.proto` and
  `api/books/v1/openapi.yaml` are hand-written; `apigen/...` is generated.
  Never hand-edit anything in `apigen/`.
- **No `pkg/` directory.** Generated code lives in `apigen/` at the module
  root. If a hand-written reusable library is ever extracted, it goes at
  the module root too — not under `pkg/`.
- **HTTP serving is wrapped in `internal/net/http/`.** `runner.go` does not
  build `*http.Server`/`h2c` inline — it calls `nethttp.New(cfg, logger)`,
  registers handlers via `AddHandler` (Connect) or `Mux()` (oapi-codegen),
  and drops `Run`/`Stop` straight into the `conc/pool`. Sibling listeners
  (e.g. `internal/net/tsnet/`) would live next to it.
- **Migrations are embedded and auto-applied** by `pgdb.NewPostgres` on boot.
- **Service is the data-access type, not Repository.** This is intentional —
  see `docs/design-decisions.md` if the user asks.

Refer the user to the `docs/` files for the long form. Do not duplicate them.

---

## 2. Global rename pass

These find/replace pairs apply across **all text files** in the project. Do
them first — most later steps assume they're done.

| Find | Replace with |
|---|---|
| `github.com/aranw/example-project-structure` | `${MODULE}` |
| `bookstore` (as a word — be careful inside the books domain, see §6) | `${BINARY}` |
| `Bookstore` | `${PROJECT_NAME}` |
| `example-project-structure` | `${BINARY}` (only in README title and any path-like references) |

Then rename these paths:

| From | To |
|---|---|
| `cmd/bookstore/` | `cmd/${BINARY}/` |
| `etc/bookstore.yaml` | `etc/${BINARY}.yaml` |

Specific files where the rename matters and what to verify after:

- `go.mod` line 1: `module ${MODULE}`
- `cmd/${BINARY}/main.go`: `var Name = "${BINARY}"` and the `Usage` string
- `justfile`: `name := "${BINARY}"` (line 1) and the `seed` recipe's
  `psql -U postgres -d ${BINARY}` (was `-d bookstore`)
- `docker-compose.yaml`: `POSTGRES_DB: ${BINARY}` and the volume name
  (`bookstore-data` → `${BINARY}-data` — also update the `volumes:` block at
  the bottom)
- `etc/${BINARY}.yaml`: the postgres URL ends in `/bookstore?sslmode=disable`
  — change the database name to `${BINARY}`
- `README.md`: title and references throughout. The Quickstart commands stay
  valid as long as the `name` in `justfile` was updated.
- All `.go` import paths (the global module rename handles this)
- `internal/cmd/server/runner.go` imports — handled by module rename, but
  re-check after §6

After this pass, run a sanity grep — there should be no remaining hits for
`aranw/example-project-structure` or `bookstore` (outside `docs/` files you
intend to delete and the books domain you're about to strip):

```sh
rg -n 'aranw/example-project-structure|bookstore|Bookstore' --hidden -g '!.git'
```

---

## 3. API style

The template ships **two transports in one binary** as a worked example:

- `api/health/v1/health.proto` — ConnectRPC over HTTP/2 (h2c), via `buf` and
  `protoc-gen-connect-go`. The handler lives in `internal/health/`.
- `api/books/v1/openapi.yaml` — REST, via `oapi-codegen`. The handler lives
  in `internal/books/`.

The user's `API` choice decides which of these stays as a reference and which
gets ripped out. **Do this step before §6** — for `openapi`-only, the books
files become the user's reference for how to add a REST entity, so do not
strip them in §6.

### `both` (default — minimal work)

Leave both transports wired. After §6 strips the books domain, the user has
ConnectRPC (health) wired and the OpenAPI tooling/codegen ready for them to
add a REST entity. No changes here.

### `openapi` (REST only)

Keep `api/books/`, `internal/books/`, and the oapi-codegen tooling so the
books domain stays as a worked REST example. **Skip §6's deletion of the
books files** — instead, leave a comment in `internal/books/handler.go`
saying "delete once you've added your own entity".

Then strip the Connect transport:

- Delete `api/health/`, `internal/health/`, `apigen/health/`
- Delete `buf.yaml` and `buf.gen.yaml`
- In `justfile`: remove the `generate-api` recipe and drop it from the
  `generate:` aggregate
- In `internal/cmd/server/runner.go`:
  - Remove imports `healthsvc ".../internal/health"` and
    `".../apigen/health/v1/healthv1connect"`
  - Remove `healthHandler := healthsvc.NewService()` and the
    `webService.AddHandler(healthPath, healthH)` registration
- `internal/net/http/` keeps the h2c wrap. h2c is harmless for plain REST,
  so the simplest path is to leave it. If the user wants it gone, edit
  `internal/net/http/server.go`: replace
  `Handler: h2c.NewHandler(mux, &http2.Server{})` with `Handler: mux` and
  drop the `golang.org/x/net/http2` and `.../h2c` imports.
- `go mod tidy` will drop `connectrpc.com/connect`,
  `google.golang.org/protobuf`, and `buf` toolchain deps. `golang.org/x/net`
  stays unless you also stripped h2c from the wrapper.

### `connect` (ConnectRPC/protobuf only)

Keep `api/health/` and the buf tooling. Strip the OpenAPI side:

- Delete `api/books/`, `internal/books/`, `apigen/books/` (this overlaps
  with §6 — that step still runs, just without surprises)
- In `justfile`: remove the `generate-openapi` recipe and drop it from the
  `generate:` aggregate
- In `go.mod`: remove the
  `tool github.com/oapi-codegen/oapi-codegen-exp/experimental/cmd/oapi-codegen`
  directive at the bottom of the file
- `go mod tidy` will drop the oapi-codegen and libopenapi deps

After this, §6 still applies for cleaning up books-related DB and config
references — but the file deletions in §6's "Delete entirely" list will
already be done.

### `none`

Strip both transports. The result is a CLI app with config + DB but no HTTP
server. This is unusual; confirm with the user that they actually want it.

- Apply both `openapi` and `connect` strip steps above
- In `internal/cmd/server/runner.go`: delete the `nethttp.New(...)` call,
  every `webService.AddHandler` / `webService.Mux()` line, the
  `p.Go(webService.Run)` line, and the `webService.Stop` call inside the
  shutdown goroutine — leave a `TODO(api):` marker where the wiring was
- Delete `internal/net/http/` (the wrapper has no consumers left)
- Remove the `server:` section from `etc/${BINARY}.yaml` and the `Server`
  field from `internal/cmd/server/config.go`
- Drop `golang.org/x/net` from `go.mod` via `go mod tidy`

---

## 4. Database variant

### `postgres` (default — no work needed)

Leave `internal/database/pgdb/`, `docker-compose.yaml`, and the migration
embedding as-is. The example `001_init.{up,down}.sql` migration creates the
books-domain tables — you'll delete those files in §6 and replace them with
an empty placeholder migration so `pgdb.NewPostgres` still has something to
embed without errors. Concretely, after §6:

- Keep `internal/database/pgdb/migrations/` as a directory.
- Add a placeholder `001_init.up.sql` containing `-- initial migration` and
  matching `001_init.down.sql` with `-- no-op`. Otherwise `//go:embed` will
  fail at compile time with no matching files.

### `sqlite`

**Not yet a first-class variant in this template.** If the user picks sqlite,
tell them honestly that the supported swap is:

1. Replace `internal/database/pgdb/` with a `sqlitedb/` package that exposes
   the same `NewSQLite(ctx, path) (*SQLite, error)` shape and a `Close()`.
2. Swap `pgx` and `pgxpool` for `modernc.org/sqlite` (pure Go, no CGO) in
   `go.mod` after stripping the postgres deps.
3. Replace `golang-migrate`'s postgres driver with its sqlite3 driver in
   `pgdb.go` (rename the file and package as you go).
4. Update `etc/${BINARY}.yaml` `database.url` to `file:./data/${BINARY}.db`
   and drop `min_conns`/`max_conns` (sqlite has a single writer).
5. Delete `docker-compose.yaml` and the `db-up`/`db-down`/`seed` justfile
   recipes (sqlite has no daemon).

Do this only if the user confirms; otherwise leave a `TODO(sqlite)` comment
in `runner.go` explaining what they asked for and stop.

### `none`

Strip the database layer entirely:

- Delete `internal/database/` (whole tree)
- Delete `docker-compose.yaml`
- Remove `db-up`, `db-down`, `seed` recipes from `justfile`
- Remove the `database:` section from `etc/${BINARY}.yaml` and the
  corresponding `Database` field from `internal/cmd/server/config.go`
- In `internal/cmd/server/runner.go`: delete the `pgdb.NewPostgres` call,
  the `pg.Close()` step in shutdown, and the `pgdb` import
- In `go.mod`: after `go mod tidy` the pgx and migrate deps will drop
  automatically

---

## 5. Queue variant

Currently only `none` is supported. If the user asks for one (NATS, Kafka,
SQS, etc.):

1. Acknowledge that the template does not yet have a queue layer.
2. Offer to add a TODO scaffold: a `internal/queue/` directory with a
   `doc.go` describing the user's chosen tech, plus a `// TODO(queue):` line
   in `runner.go` where wiring would happen.
3. Do not add the dependency, do not import a client library, do not invent
   an integration.

If the user accepts the TODO, that is the entire change.

---

## 6. Strip the books domain

> Skip this section entirely if the user picked `API = openapi` — the books
> domain is their REST reference and §3 has already told you to keep it.

The books domain exists only as a worked example. Remove it cleanly:

**Delete entirely:**
- `api/books/`
- `internal/books/` (handler.go + handler_test.go)
- `internal/database/books/` (service.go + service_test.go)
- `apigen/books/` (generated)
- `internal/database/pgdb/queries/books.sql`
- `internal/database/pgdb/dbgen/` contents specific to books — easiest is to
  delete the whole `dbgen/` directory and let `just generate-sql` regenerate
  it as empty (or skip the regen if no queries remain)
- `etc/seed.sql`
- The books-related migration: `internal/database/pgdb/migrations/001_init.{up,down}.sql`
  (replace per §4 if keeping postgres)

**Edit `internal/cmd/server/runner.go`:**
- Remove imports: `bookshandler "..."/internal/books`,
  `booksdb ".../internal/database/books"`,
  `booksv1 ".../apigen/books/v1"`
- Remove the `booksService := &booksdb.Service{...}` line
- Remove the `booksHandler := bookshandler.NewHandler(booksService)` line
- Remove the `booksv1.HandlerFromMux(booksHandler, mux)` line

**Edit `buf.gen.yaml` / `sqlc.yaml`:** these stay as-is (they reference
directories, not specific entities). After deleting `queries/books.sql` and
running `just generate-sql`, sqlc may emit an empty package — that's fine.

**Edit `README.md`:** drop the books-specific curl examples; keep the health
ConnectRPC example as-is (health stays).

**Edit `docs/`:** decide with the user — most of these reference books
heavily. Two reasonable defaults:
- Keep `design-decisions.md` and `lifecycle.md` (general); rewrite
  `adding-an-entity.md` to be a placeholder that says "follow the books
  example in the template repo" and links back here.
- Delete `docs/` entirely if the user wants a minimal start. Ask which.

After stripping, run:

```sh
go mod tidy
just generate-sql || true   # may be a no-op now
go build ./...               # verify the project compiles
```

If `go build` fails, the most likely causes are missed import sites in
`runner.go` or a stale generated file in `apigen/`.

---

## 7. License

- `MIT` / `Apache-2.0`: replace `LICENSE` with the standard text and update
  the copyright line to the current year and the user's name (ask if
  unknown — do not invent one).
- `none`: delete `LICENSE` and remove any reference from `README.md`.
- `keep`: leave `LICENSE` alone — but note this preserves Aran Wilkinson's
  copyright line, which is rarely what a new project wants. Confirm with the
  user before choosing this.

---

## 8. Final checks

Before reporting done:

1. `rg -n 'aranw/example-project-structure|bookstore|Bookstore' --hidden -g '!.git'`
   should return nothing.
2. `go build ./...` should succeed.
3. `go vet ./...` should be clean.
4. The directory tree at the top level should look roughly like (contents of
   `api/`, `internal/`, and `apigen/` depend on the API choice):
   ```
   ├── api/                       # health/ if connect|both, books/ if openapi|both
   ├── buf.yaml, buf.gen.yaml     # only if API == connect|both
   ├── cmd/${BINARY}/
   ├── etc/${BINARY}.yaml
   ├── internal/
   │   ├── cmd/server/
   │   ├── database/              # only if DB != none
   │   ├── net/http/              # only if API != none
   │   ├── health/                # only if API == connect|both
   │   └── books/                 # only if API == openapi (kept as REST reference)
   ├── apigen/                    # generated; subdirs match api/ (flat — no api/ subdir)
   ├── go.mod
   ├── justfile
   ├── README.md
   └── docker-compose.yaml        # only if DB == postgres
   ```

Do not run the server or tests unless the user asks. Report what was changed
and the next command they should run (`just db-up && just run` for postgres,
`just run` for sqlite/none).
