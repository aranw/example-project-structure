# Getting started

## Prerequisites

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

### Why `oapi-codegen-exp` and not `oapi-codegen`?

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

## Start Postgres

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

## Run the server

```sh
just run
```

That executes `go run ./cmd/bookstore server --config etc/bookstore.yaml`.
Migrations apply on first start, so the tables exist after the server is up.

## Seed some data

Once the server has started at least once (so migrations have run), load the
sample books/authors/genres:

```sh
just seed
```

The seed is idempotent (`ON CONFLICT DO NOTHING`), so you can re-run it
freely.

## Hit the endpoints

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

## Run the tests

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

## Regenerate code

```sh
just generate          # everything
just generate-api      # buf generate (protobuf + Connect)
just generate-openapi  # oapi-codegen
just generate-sql      # sqlc generate
```
