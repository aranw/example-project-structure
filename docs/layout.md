# Repository layout

```
example-project-structure/
├── api/                              # API source-of-truth schemas
│   ├── health/v1/health.proto        # ConnectRPC service definition
│   └── books/v1/
│       ├── openapi.yaml              # REST contract
│       └── oapi-codegen.yaml         # Codegen config for oapi-codegen
├── cmd/bookstore/                    # Binary entry point
│   ├── main.go                       # urfave/cli v2 app, injects Name/Version via ldflags
│   └── server.go                     # `server` subcommand: loads config, runs Runner
├── etc/
│   ├── bookstore.yaml                # Example YAML config
│   └── seed.sql                      # Sample books/authors/genres for local dev
├── internal/
│   ├── cmd/server/                   # Server wiring (still *internal*, not a library)
│   │   ├── config.go                 # YAML config struct + Validate(); loaded via yamlcfg
│   │   └── runner.go                 # Manual DI: pg → services → handlers → nethttp.Server
│   ├── database/
│   │   ├── pgdb/
│   │   │   ├── pgdb.go               # *pgxpool.Pool wrapper + Queries/QueriesWithTx closures
│   │   │   ├── migrations/           # NNN_*.up.sql / .down.sql, embedded & auto-applied
│   │   │   ├── queries/              # sqlc query files
│   │   │   └── dbgen/                # sqlc output (generated)
│   │   └── books/service.go          # Data-access Service for the book entity
│   ├── books/handler.go              # OpenAPI ServerInterface impl; converts domain → API types
│   ├── health/service.go             # ConnectRPC HealthService impl
│   └── net/http/server.go            # h2c-wrapped *http.Server with Run/Stop for conc/pool
├── apigen/                           # protoc / oapi-codegen output (generated)
├── buf.yaml / buf.gen.yaml           # protobuf lint + codegen config
├── sqlc.yaml                         # sqlc config
├── docker-compose.yaml               # Postgres for local dev
├── justfile                          # task runner
└── go.mod
```

The directories below are presented in roughly the order a request would
travel: schema (`api/`) → entry point (`cmd/`) → wiring (`internal/cmd/`) →
domain packages (`internal/<name>/`) → data access (`internal/database/`) →
generated artifacts (`apigen/`). The deeper rationale for the separations
(Service vs Repository, package-by-feature, transport-agnostic wiring) lives
in [design-decisions.md](design-decisions.md); this page is the map.

Note there is no `pkg/` directory. See ["What's deliberately
absent"](#whats-deliberately-absent) below for the rationale.

## `api/` — schema is the contract

Hand-written interface definitions, one subdirectory per API surface, versioned
(`v1/`) from day one. Two formats coexist because the example demonstrates
both transports: `*.proto` for ConnectRPC, `openapi.yaml` for REST. Codegen
config lives next to the schema it configures (`oapi-codegen.yaml` next to
`openapi.yaml`) so a reader sees the inputs and the knobs together.

Nothing in `api/` is generated. Everything generated *from* it lands in
`apigen/`. The split lets you `rm -rf apigen/` and rebuild without fear, and
makes review diffs honest — schema changes show up here.

## `cmd/<binary>/` — one binary, subcommand-shaped

A single Go module produces a single binary. `main.go` is intentionally tiny:
it constructs the `urfave/cli` app and registers subcommands. `Name` and
`Version` are package-level `var`s so the `justfile` can inject real values
via `-ldflags` at build time and tests/dev runs get the placeholder defaults.

Subcommands live in their own files (`server.go` defines `server`). New
operational commands — `migrate`, `seed`, `worker` — would each get their own
file here, keeping `main.go` boring. The subcommand functions stay thin:
parse flags, load config, hand off to a `Runner` in `internal/cmd/<command>/`.

## `etc/` — application configuration

Configuration for the app, in whatever format suits it — YAML, JSON, TOML,
CUE, plain SQL, etc. The example ships `bookstore.yaml` (runtime config) and
`seed.sql` (sample data for local dev), but the directory is not opinionated
about format or count.

Files here can be either edited at runtime by an operator or embedded into
the binary with `//go:embed` — the choice depends on what the file is for.
Defaults that ship with the binary and shouldn't drift across deployments
are good embed candidates; per-environment overrides usually aren't. The
example loads `bookstore.yaml` from disk so an operator can swap it; a
production setup might embed a baseline and layer environment overrides on
top.

## `internal/` — application code, package-by-feature

Go's `internal/` rule prevents anything outside this module from importing
these packages, so this is where everything domain-specific lives. The
convention inside `internal/` is **package-by-feature** (`internal/books/`,
`internal/health/`) rather than package-by-layer (`internal/handlers/`,
`internal/services/`). The reasons are in
[design-decisions.md](design-decisions.md#domains-group-under-internalentity);
the practical effect is that adding or deleting a domain is a single
directory operation.

### `internal/cmd/<command>/` — wiring, not a library

`internal/cmd/server/` holds the code that turns a parsed `server` subcommand
into a running process: `config.go` defines and validates the YAML schema,
`runner.go` is the manual-DI assembly point. This sits under `internal/`
because nobody outside this module should import it, and under `cmd/` because
it belongs *to* a specific subcommand — a future `migrate` subcommand would
get a sibling `internal/cmd/migrate/`.

`runner.go` is the single seam where transports, storage, and lifecycle meet.
That's where you wire a new domain in, and it's where cross-cutting concerns
(observability, middleware, auth) slot in when they're added —
see [extending.md](extending.md). For details on how configuration is loaded
and how environment variables interact with the YAML file, see
[configuration.md](configuration.md).

### `internal/database/` — data access

Two kinds of thing live here, and they're kept separate:

- **Infrastructure** in `internal/database/pgdb/`: the `*pgxpool.Pool`
  wrapper, embedded migrations, sqlc inputs (`queries/`) and outputs
  (`dbgen/`). This is the only package that imports `pgx` directly.
- **Domain data-access Services** in `internal/database/<entity>/`: one
  package per entity (`books/`), each exposing a `Service` struct with
  methods that take a `context.Context` and return domain types — never
  `pgx` types and never `sqlc`-generated row structs.

The `pgdb` package gives every Service the same handle (`*pgxpool.Pool`
plus the generated `Queries`); each Service decides which queries it owns.
The naming is `Service` rather than `Repository` on purpose — see
[design-decisions.md](design-decisions.md#data-access-is-a-service-not-a-repository).

### `internal/net/<protocol>/` — listener wrappers

Thin wrappers around standard-library transports, shaped to plug straight
into the `runner.go` lifecycle (a `Run(ctx) error` that blocks and a
`Stop(ctx) error` that drains, both safe to pass to `(*pool.ContextPool).Go`).
The example ships `internal/net/http/`: an h2c-wrapped `*http.Server`
exposing `New(Config, *slog.Logger)`, `Mux()` (for codegen registrars like
`oapi-codegen`'s `HandlerFromMux`), `AddHandler(path, handler)` (for the
`(path, handler)` pairs ConnectRPC returns), `Run`, and `Stop`.

The package is named `http` to mirror the stdlib path; consumers alias it on
import as `nethttp`. New listeners (a Tailscale `tsnet`, a UNIX-socket admin
listener, a separate metrics endpoint) sit as siblings under `internal/net/`,
keeping `runner.go` free of transport-specific boilerplate.

### `internal/<name>/` — one package per coherent unit

One Go package per coherent unit of responsibility, named after that unit.
The placeholder is `<name>` rather than `<entity>` or `<feature>` because
the slot is broader than either of those words suggests: any of the shapes
below is a legitimate use.

**A. Transport handler + domain glue (the `internal/books/` shape).** Owns
the HTTP/RPC handler for a domain plus the logic specific to it: input
validation, request shaping, response composition, conversions between the
data-access Service's domain types and the API's generated types.

**B. Pure domain logic with no transport.** Types, business rules, and
helpers that other packages call in-process. There may be no `Handler` and
no HTTP/RPC binding at all — the package is consumed via Go function calls
from `runner.go` or from another `internal/<name>/` package.

**C. Driver / protocol adapter.** A package that wraps a wire protocol or
external system (a Modbus driver, an MQTT client, an SDK shim). Its surface
is whatever the rest of the app needs to call; it doesn't have to look like
a handler or a domain.

**D. Background worker / processor.** Long-running goroutines started from
`runner.go` (a batcher, a scheduled poller, a queue consumer). The package
exposes a `Run(ctx) error`-shaped entry point that drops into
`(*pool.ContextPool).Go`.

The boundary rule applies regardless of shape: generated API types do not
leak into the data-access layer, and `sqlc` row structs do not leak into
this layer. Tests sit next to the code (`handler_test.go` for shape A,
analogous `_test.go` files for the others); database-backed tests for the
data-access Service live alongside it in
`internal/database/<entity>/service_test.go` and use `testcontainers-go`.

When you can't decide which shape a new package is, name it after what it
*owns* (a noun — `books`, `metric`, `batcher`) rather than what it *does* (a
verb — `processing`, `handling`). The shape will become obvious as the
package grows; the name should not have to change.

## `apigen/` — generated API code, committed, importable

Everything in `apigen/` is produced by codegen — `protoc` + `connect-go`
for protobuf services, `oapi-codegen` for OpenAPI. It's committed so
consumers don't need the generator toolchain to build the binary, and so PR
diffs surface API changes (schema and generated together).

The name is a `<subject>gen` form, matching `internal/database/pgdb/dbgen/`
(sqlc's output). The directory name is set in `buf.gen.yaml` and
`api/<service>/v*/oapi-codegen.yaml` — it's not magic, just a convention
chosen to be honest about what's inside.

`apigen/` sits at the module root rather than under `internal/` because the
schema-first API contract is already public — an external Go client could
reasonably import `apigen/...` directly. Hand-written code does not belong
here; everything in this tree must be reproducible by `just generate`.

The exception is `internal/database/pgdb/dbgen/`, sqlc's output. That stays
under `internal/` because it's tightly coupled to the database schema and
should never be imported outside this module.

## Root files

| File | Purpose |
|---|---|
| `go.mod` / `go.sum` | Module definition; the `tool` directive at the bottom pins `oapi-codegen-exp` so `go run` resolves a reproducible version |
| `buf.yaml` / `buf.gen.yaml` | Protobuf lint config and codegen plugins; outputs land in `apigen/` (the `out:` setting controls the dir name) |
| `sqlc.yaml` | Maps `internal/database/pgdb/queries/*.sql` to generated Go in `internal/database/pgdb/dbgen/` |
| `docker-compose.yaml` | Postgres 17 for local dev; the only thing in the file. Tests use `testcontainers-go` instead and don't depend on this being up |
| `justfile` | Task runner. Single source of truth for the binary name (`name :=` at the top), so `just run` / `just build` / `just seed` all stay in sync |
| `LICENSE`, `README.md`, `.gitignore` | Standard |

## What's deliberately absent

A short list of things you might expect to find but won't, and where they'd
go if added:

- **No `pkg/`** — the stdlib doesn't use one and the modern Go community
  has largely moved away from it. Generated artifacts live in `apigen/` (their
  own tree because they're a single chunk to `rm -rf` and rebuild). If a
  genuinely reusable hand-written library is ever extracted from this
  module, it goes at the module root (e.g. `assert/`, `securestrings/`),
  not under `pkg/`.
- **No `models/`, `types/`, or `dto/`** — domain types live in the package
  that owns them (`internal/database/<entity>/` for storage-shaped types,
  `internal/<name>/` for handler-side conversions). Shared "types"
  packages tend to become gravity wells; see
  [design-decisions.md](design-decisions.md#domains-group-under-internalname).
- **No `pkg/middleware/` or `internal/middleware/`** — middleware would
  attach in `runner.go` around the mux, defined inline or in
  `internal/cmd/server/middleware.go`. See [extending.md](extending.md).
- **No DI framework** — `runner.go` does the wiring by hand in a fixed
  order; the layering rules in
  [design-decisions.md](design-decisions.md#layering-rules) explain why.
