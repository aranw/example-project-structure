# example-project-structure

A **structural reference** for a small Go HTTP/RPC service backed by PostgreSQL.
The goal is to show one opinionated layout for a production-style service — not
to ship a real bookstore.

The service exposes two API styles from a single binary:

- **ConnectRPC** (over HTTP/2 with h2c) for `health.v1.HealthService`
- **OpenAPI 3.1.1 / REST** for the bookstore domain (`/books`, `/books/{id}`)

The domain is deliberately minimal (book / author / genre) — just enough to show
joins and type conversions without drowning the structure in features.

## Layout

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
│   │   ├── config.go                 # YAML config struct + Validate() with defaults
│   │   └── runner.go                 # Manual DI: pg → services → handlers → mux → h2c server
│   ├── database/
│   │   ├── pgdb/
│   │   │   ├── pgdb.go               # *pgxpool.Pool wrapper + Queries/QueriesWithTx closures
│   │   │   ├── migrations/           # NNN_*.up.sql / .down.sql, embedded & auto-applied
│   │   │   ├── queries/              # sqlc query files
│   │   │   └── dbgen/                # sqlc output (generated)
│   │   └── books/service.go          # Data-access Service for the book entity
│   ├── books/handler.go              # OpenAPI ServerInterface impl; converts domain → API types
│   └── health/service.go             # ConnectRPC HealthService impl
├── pkg/gen/api/                      # protoc / oapi-codegen output (generated)
├── buf.yaml / buf.gen.yaml           # protobuf lint + codegen config
├── sqlc.yaml                         # sqlc config
├── docker-compose.yaml               # Postgres for local dev
├── justfile                          # task runner
└── go.mod
```

## Design decisions

A few choices drive the shape of this repo. The layering rules that come after
are a consequence of these decisions, not the other way round.

### Data access is a `Service`, not a `Repository`

`Repository` is the more familiar name, but it carries a common assumption:
one repository per table, a thin CRUD surface, 1-to-1 with the schema. That
model doesn't carry its weight once queries start joining across tables. You
end up with `BookRepository`, `AuthorRepository`, `GenreRepository` — and then
a new layer above them (a "service" or "query object" or "use-case") whose
only job is to stitch repositories together and reconcile their return types.

This repo collapses that. `internal/database/<entity>/service.go` owns the
queries for that entity regardless of whether a single query touches one table
or five. `books.Service.GetByID` joins `books`, `authors`, and `genres` in
one SQL statement and returns a single hydrated `Book`. No second layer, no
per-table abstraction, no "which repository owns this join?" conversations.

If a query cuts across entities enough that it doesn't sit comfortably in any
single `internal/database/<entity>/` package, that's a signal to make a new
data-access Service for that *query shape* — not to re-introduce a repository
layer beneath it.

### Domains group under `internal/<entity>/`

Top-level packages under `internal/` are grouped by domain (`internal/books/`,
`internal/health/`), not by technical layer (`internal/handlers/`,
`internal/services/`). Each domain package owns the handler for that domain
plus any domain-specific logic — validation rules, request-to-query shaping,
response composition, anything that's meaningful for that entity but not
meaningful for anything else.

This keeps domain concerns local. Adding `publisher` means creating
`internal/publishers/` and `internal/database/publishers/` — you don't touch
a shared `handlers` package, a shared `services` package, and a shared
`models` package on the way. And when you delete a domain, everything that
was domain-specific goes with it.

The deeper reason, though, is about what happens over time. Package-by-layer
tends to create **gravity wells**: `services/`, `models/`, `repository/`,
`utils/` become dumping grounds where engineers reach for generic,
"adaptable-to-every-use-case" abstractions. By the time anyone notices, the
generalisation is costing more than it's saving — and the layer packages
have become harder to delete than the domains they serve. Package-by-feature
pushes that decision earlier: because there's no default landing zone for
"shared stuff," anything pulled into a shared package has to be justified as
genuinely shared, rather than drifting there by gravity.

### Adaptable for both OpenAPI and RPC

The same wiring supports both transport styles from one binary. `internal/health/`
implements a ConnectRPC handler; `internal/books/` implements an
oapi-codegen `ServerInterface`. Both are registered on the same
`http.NewServeMux()` in `runner.go`, and the whole thing is served behind
`h2c` so ConnectRPC's HTTP/2 requirement and plain REST can share a port.

Adding a new RPC service or a new REST API is the same shape of change:
describe it under `api/`, generate the server stub, put the implementation
under `internal/<entity>/`, register it in `runner.go`. The mux is the
integration point.

## Layering rules

The layering is enforced by naming and package boundaries:

1. **`internal/database/<entity>/` = data access, called `Service`.** Its
   job is to coordinate SQL queries and convert `sqlc`-generated row structs
   into plain domain types.
2. **`internal/<entity>/` = transport + domain-specific logic.** Handlers
   implement the generated server interface (OpenAPI `ServerInterface` or
   ConnectRPC handler interface) and convert the data-access Service's
   domain types into API types. `sqlc` types never leak across this
   boundary.
3. **`internal/cmd/server/runner.go` wires everything by hand.** No wire,
   no fx, no DI framework. The order is fixed: logger → config → Postgres →
   data-access services → handlers → mux → h2c server → graceful shutdown.
4. **API schemas live under `api/`; generated code lives under
   `pkg/gen/api/` or `internal/database/pgdb/dbgen/`.** Generated code is
   committed.

## Server lifecycle and graceful shutdown

Signal handling, startup, and shutdown are split deliberately across two
files so each has one job.

### 1. `cmd/bookstore/server.go` — own the OS, hand off a context

```go
ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
defer stop()
return server.NewRunner(cfg).Run(ctx)
```

`signal.NotifyContext` wraps `context.Background()` with a cancel function
that fires on `SIGINT` or `SIGTERM`. That's all OS-level concern: the
`main` package owns it, and everything below gets a plain
`context.Context`. `Runner.Run` doesn't import `os/signal` at all — a test
can cancel it programmatically, another caller could drive it from a
parent service, and none of them need to know about signals.

### 2. `internal/cmd/server/runner.go` — run and shut down in one pool

The interesting bit is how `Runner.Run` composes serving and draining:

```go
p := pool.New().WithContext(ctx).WithCancelOnError()

p.Go(func(ctx context.Context) error {
    if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
        return fmt.Errorf("serve: %w", err)
    }
    return nil
})

p.Go(func(ctx context.Context) error {
    <-ctx.Done()
    shutdownCtx, cancel := context.WithTimeout(context.Background(), r.Config.Server.ShutdownTimeout)
    defer cancel()

    // Shutdown order is fixed: drain HTTP first so in-flight requests
    // can still reach Postgres, then close the pool. Collect every
    // failure so one late-stage error doesn't hide an earlier one.
    var errs []error

    logger.Info("server shutting down")
    if err := srv.Shutdown(shutdownCtx); err != nil {
        errs = append(errs, fmt.Errorf("http shutdown: %w", err))
    }

    logger.Info("closing database pool")
    pg.Close()

    return errors.Join(errs...)
})

return p.Wait()
```

[`sourcegraph/conc`](https://github.com/sourcegraph/conc)'s
`pool.New().WithContext(ctx).WithCancelOnError()` gives three behaviours
this flow depends on:

- **`.WithContext(ctx)`** — the outer (signal-driven) context is the
  pool's lifecycle input. Goroutines launched via `p.Go` receive a child
  context derived from it.
- **`.WithCancelOnError()`** — if any goroutine returns a non-nil error,
  the pool cancels its child context so the others wind down. If serving
  fails, shutdown still runs. If shutdown fails, serving is told to stop.
- **`.Wait()`** — blocks until every goroutine returns, then propagates
  the first non-nil error upward.

### 3. How the pieces compose at shutdown

1. `SIGINT` / `SIGTERM` arrives at the process.
2. `signal.NotifyContext` cancels the context handed to `Run`.
3. The pool propagates that cancellation to its two child contexts.
4. The **shutdown goroutine** unblocks on `<-ctx.Done()` and calls
   `srv.Shutdown(shutdownCtx)` — with a **fresh** `context.Background()`
   carrying the configured `ShutdownTimeout`. This is the subtle bit: the
   parent context is already cancelled, so passing it to `Shutdown` would
   make it return immediately without draining. A new timeout-bounded
   context gives in-flight requests a real window to finish.
5. `srv.Shutdown` stops accepting new connections and waits for active
   ones to complete (or for the timeout to expire). Crucially, the
   in-flight requests are still running — and they may still be talking
   to Postgres. The pgx pool **must stay open** while this drain is
   happening.
6. That unblocks the **serve goroutine**: `srv.ListenAndServe()` returns
   `http.ErrServerClosed`, which we explicitly treat as non-error.
7. The shutdown goroutine moves on to `pg.Close()` — only now, with no
   HTTP traffic left, is it safe to tear down the database pool. Any
   error from `srv.Shutdown` is held in `errs` rather than returned
   early, so the pool is closed regardless.
8. The shutdown goroutine returns `errors.Join(errs...)` (nil when
   nothing failed); `p.Wait()` returns; `Run` returns and the process
   exits cleanly.

### Why the shutdown goroutine owns teardown, and why `errors.Join`

An earlier version of this file had `defer pg.Close()` at the top of
`Run`, right after `pgdb.NewPostgres` succeeded. That works — defers
run after `p.Wait()` returns — but it makes the shutdown order
*implicit*: correct only because the pool happens to block until both
goroutines finish.

Explicit serial shutdown inside the goroutine, with `errors.Join`, is
the pattern this repo uses instead. Two properties fall out of it:

- **Order is obvious.** Read top to bottom: `srv.Shutdown` runs, *then*
  `pg.Close` runs. No reliance on defer stacking order, no split across
  two files.
- **No error swallows another.** If `srv.Shutdown` times out (e.g. a
  handler is wedged) and a future teardown step also fails, both errors
  propagate up through `errors.Join`. A naive `if err := ...; return
  err` would skip the remaining cleanup, leave resources in an
  indeterminate state, and only surface the first failure.

Adding another ordered resource (cache, message queue, background
worker, upstream client) is a localised change: append the next step
after `pg.Close()`, and if it returns an error, append to `errs`. The
shutdown sequence grows in one place, in the order things need to stop.

### Extending the shutdown sequence

The shape scales naturally as the service picks up more live resources.
A fuller service might have a background worker reading off a queue, a
Kafka producer flushing an outbox, a Redis cache, a read-replica pool
alongside the primary, and the HTTP server. None of that changes the
structure — each resource just adds one more block to the same
top-to-bottom sequence:

```go
p.Go(func(ctx context.Context) error {
    <-ctx.Done()
    shutdownCtx, cancel := context.WithTimeout(context.Background(), r.Config.Server.ShutdownTimeout)
    defer cancel()

    var errs []error

    // 1. Stop accepting new HTTP requests; let in-flight finish.
    logger.Info("http server shutting down")
    if err := srv.Shutdown(shutdownCtx); err != nil {
        errs = append(errs, fmt.Errorf("http shutdown: %w", err))
    }

    // 2. Tell the background worker to stop pulling new jobs, let it
    //    finish the one it's on. Worker may still talk to Kafka / DB
    //    while draining, so it has to stop before them.
    logger.Info("worker stopping")
    if err := worker.Stop(shutdownCtx); err != nil {
        errs = append(errs, fmt.Errorf("worker stop: %w", err))
    }

    // 3. Flush the outbound producer so buffered messages land.
    logger.Info("kafka producer flushing")
    if err := producer.Flush(shutdownCtx); err != nil {
        errs = append(errs, fmt.Errorf("kafka flush: %w", err))
    }

    // 4. Close the cache. Nothing else reads from it now.
    logger.Info("cache closing")
    if err := cache.Close(); err != nil {
        errs = append(errs, fmt.Errorf("cache close: %w", err))
    }

    // 5. Close database pools last. Everything above depended on them.
    logger.Info("read-replica pool closing")
    replica.Close()
    logger.Info("primary pool closing")
    pg.Close()

    return errors.Join(errs...)
})
```

Three things to notice about how the pattern stays consistent:

- **Order is governed by dependency, not convenience.** The rule is
  simple: if A might talk to B while winding down, A stops first.
  Handlers talk to the pool → HTTP drains before the pool closes. The
  worker writes to Kafka *and* the DB → worker stops before both.
  Caches sit in front of the primary → cache closes before the pool.
  Reading the sequence top-to-bottom is the same as reading the
  dependency graph from the top down.

- **Every fallible step captures into `errs`, never returns early.** A
  timed-out HTTP drain and a Kafka flush failure might both happen on
  the same shutdown — `errors.Join` surfaces both. An early return
  would hide whichever one happened second and, worse, skip the
  cleanup that follows. The pattern guarantees every step runs.

- **The goroutine count doesn't change.** Even with five resources,
  there are still exactly two pool goroutines: one serving, one
  orchestrating teardown. Resources aren't each their own goroutine
  with their own shutdown logic; they're serialised steps within the
  single shutdown goroutine. That keeps the teardown sequence
  inspectable from one file instead of scattered across every package
  that happens to own a resource.

If a step genuinely needs to run concurrently with another (e.g. two
independent downstream clients that can flush in parallel), the shape
is a nested `errgroup.Group` or `conc.WaitGroup` inside that step —
contained, still surfacing its combined error back into `errs`. The
top-level sequence stays serial.

### Why this shape

- **One-way error flow.** If either goroutine returns an error, the other
  one winds down automatically via `WithCancelOnError`. There's no
  hand-rolled "serving failed, also stop trying to shut down" logic to
  get wrong.
- **Signals are not special.** The shutdown goroutine doesn't care
  whether its context was cancelled by `SIGTERM` or by a serve error —
  either way, it calls `srv.Shutdown`. You get the same drain behaviour
  whether the OS is stopping the process or something in-process is.
- **Stays a library, not a framework.** `Run(ctx)` is an ordinary
  function that takes a context and returns an error. Tests can drive
  it with `context.WithCancel`; another process could embed it. The
  signal-handling stays in `main`, where it belongs.

`conc/pool` is doing the same job an `errgroup.Group` would — pick
either; this repo happens to use `conc` for its slightly cleaner API.

## Getting started

### Prerequisites

- Go 1.25+
- [`just`](https://github.com/casey/just)
- [`buf`](https://buf.build) (for protobuf)
- [`sqlc`](https://sqlc.dev)
- Docker (for the bundled `docker-compose.yaml`) — or any Postgres you can
  point `etc/bookstore.yaml` at

The OpenAPI generator is
[`oapi-codegen-exp`](https://github.com/oapi-codegen/oapi-codegen-exp).
It's declared in `go.mod` under a `tool` directive, so `go run` picks it up
without a separate install.

#### Why `oapi-codegen-exp` and not `oapi-codegen`?

The original [`oapi-codegen`](https://github.com/oapi-codegen/oapi-codegen)
is the mainline generator most Go teams know. It's stable, widely deployed,
and — as of writing — still built on top of `kin-openapi`, which only
understands **OpenAPI 3.0.x**. Pointing it at a 3.1 spec produces a
warning ("some functionality may not be available") and you quietly lose
anything 3.1-specific.

`oapi-codegen-exp` is the experimental rewrite that targets **OpenAPI 3.1**
properly via [`libopenapi`](https://github.com/pb33f/libopenapi). It also
drops the `kin-openapi`/`runtime` dependency chain, so the generated code
has a smaller transitive footprint (e.g. `Nullable[T]` is part of the
generated package rather than an external type).

The tradeoff: it's **cutting-edge**. The API, config format, and generated
output are all subject to change, and the repo itself warns that breaking
changes will happen. If that's not acceptable for your project, stick with
the mainline `oapi-codegen` — but you'll need to downgrade the spec to
`openapi: 3.0.x` and use the 3.0-compatible config format.

This repo picks the experimental generator because it's a reference for
**current** practice with OpenAPI 3.1, and `oapi-codegen-exp` is the path
most likely to converge on the long-term answer. Swapping it back to
mainline is a localised change: the spec version, the `oapi-codegen.yaml`
config shape, and the `Date`/`UUID` types in `internal/books/handler.go`.

### Start Postgres

A `docker-compose.yaml` ships a Postgres 17 instance on `localhost:5433`
(port 5433 to avoid clashing with any host Postgres on 5432 — the default
in `etc/bookstore.yaml` matches):

```sh
just db-up    # bring Postgres up in the background
just db-down  # tear it down
```

> **Note.** I don't usually commit `docker-compose.yaml` or a `seed.sql` in
> my own services — in a real project the database is shared infrastructure
> and the team has its own conventions for local dev. They're included here
> purely because a standalone reference repo should work end-to-end out of
> the box. Take them or leave them.

Migrations are **embedded** via `//go:embed` and applied automatically by
`pgdb.NewPostgres` on startup. You don't run them manually.

### Run the server

```sh
just run
```

That executes `go run ./cmd/bookstore server --config etc/bookstore.yaml`.
Migrations apply on first start, so the tables exist after the server is up.

### Seed some data

Once the server has started at least once (so migrations have run), load the
sample books/authors/genres:

```sh
just seed
```

The seed is idempotent (`ON CONFLICT DO NOTHING`), so you can re-run it
freely.

### Hit the endpoints

ConnectRPC health check via `buf curl`:

```sh
buf curl \
  --schema api/health/v1/health.proto \
  --protocol connect \
  --http2-prior-knowledge \
  http://localhost:8080/health.v1.HealthService/Check
```

REST endpoints (matched against the seed data):

```sh
# Fetch a specific book with hydrated author + genre
curl http://localhost:8080/books/2942867b-3a18-4cae-99e1-2f2816110b07

# Substring search on title
curl 'http://localhost:8080/books?query=go'

# Filter by genre slug
curl 'http://localhost:8080/books?genre=fantasy&limit=10'
```

### Run the tests

```sh
just test
```

The suite demonstrates one pattern per layer:

- `internal/cmd/server/config_test.go` — pure unit test for config defaults
  and validation.
- `internal/health/service_test.go` — pure unit test for the ConnectRPC
  handler (no transport needed).
- `internal/database/books/service_test.go` — data-access Service against a
  real Postgres booted by `testcontainers-go`.
- `internal/books/handler_test.go` — full-stack integration: `httptest` →
  mux → handler → Service → Postgres.

The shared test helper in `internal/database/pgdb/pgdbtest/` boots a
throwaway Postgres container once per `go test` process and truncates the
domain tables between cases. DB-backed tests auto-skip (`t.Skipf`) if
Docker isn't reachable, so `go test ./...` is safe on machines without it.

Because handlers depend on the data-access Service by struct field — no
interface — handler tests go through the real stack. This is consistent
with the design: the Service *is* the abstraction. If you need to fake
anything to write a useful test, that's a signal the layering has drifted.

### Regenerate code

```sh
just generate          # everything
just generate-api      # buf generate (protobuf + Connect)
just generate-openapi  # oapi-codegen
just generate-sql      # sqlc generate
```

## How to add a new entity

Say you're adding `publisher`.

1. **Describe the API surface.** Add request/response shapes to
   `api/books/v1/openapi.yaml` (for REST) or a new `.proto` under `api/<svc>/v1/`
   (for ConnectRPC).
2. **Add a migration** — `internal/database/pgdb/migrations/002_publishers.up.sql`
   and the matching `.down.sql`.
3. **Write sqlc queries** in `internal/database/pgdb/queries/publishers.sql`.
4. **Run `just generate`** to regenerate API code and `dbgen` queries.
5. **Create a data-access Service** at
   `internal/database/publishers/service.go` with the usual shape:

   ```go
   type Service struct { Postgres *pgdb.Postgres }
   func (s *Service) GetByID(ctx context.Context, id string) (*Publisher, error) { ... }
   ```

   Every method bodies out as `s.Postgres.Queries(ctx, func(ctx, q) error { ... })`.
6. **Create a handler** at `internal/publishers/handler.go` that implements the
   relevant generated server interface and converts between domain and API types.
7. **Wire it in `internal/cmd/server/runner.go`** — construct the Service,
   construct the handler, register it on the mux. Keep the order:
   services first, handlers second, mux registration last.

If you ever feel like adding a new layer to accommodate an entity, stop and
question it. The layers here are the contract.

## Extending this layout

This repo is deliberately bare — no observability, no middleware, no auth.
The layout leaves obvious places for those things when a real service needs
them.

### Observability (`internal/o11y`)

The example logs with plain `log/slog` JSON and nothing else. If you want
tracing and structured telemetry, the natural place is a new `internal/o11y`
package:

- It would own OpenTelemetry setup — exporter config from YAML, trace
  provider, meter provider, and a `slog` handler that bridges to OTel logs.
- `runner.go` would call `o11y.Init(ctx, cfg.O11y)` early (before Postgres)
  and defer its shutdown last.
- Packages that do meaningful work would declare a package-scoped tracer,
  e.g. `var tracer = o11y.Tracer()` at the top of `internal/books/handler.go`
  and `internal/database/books/service.go`, and span the important entry
  points.

Nothing else in the layout has to change to accommodate this — `runner.go`
is the single seam where it gets wired in.
