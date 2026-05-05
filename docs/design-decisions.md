# Design decisions

A few choices drive the shape of this repo. The layering rules that come after
are a consequence of these decisions, not the other way round.

## Idiomatic Go over DDD vocabulary

Rich Domain Models, aggregates, value objects, bounded contexts — that
vocabulary comes from Java and C#, where the language has the machinery
to support it: inheritance, abstract classes, access modifiers. Translated
into Go it tends to produce verbose, over-engineered code that fights the
language rather than working with it. Idiomatic Go leans toward plain
structs, small interfaces discovered at the point of use, and packages
that do one thing.

This layout aims for just enough structure to keep concerns separated,
without importing a pattern catalogue to justify it. The decisions that
follow — `Service` instead of `Repository`, package-by-feature instead
of package-by-layer, manual wiring in `runner.go` instead of a DI
container — all sit on that foundation. None of them need DDD vocabulary
to make sense; they just need Go's grain taken seriously.

## Data access is a `Service`, not a `Repository`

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

## Domains group under `internal/<name>/`

Top-level packages under `internal/` are grouped by domain (`internal/books/`,
`internal/health/`), not by technical layer (`internal/handlers/`,
`internal/services/`). Each domain package owns the handler for that domain
plus any domain-specific logic — validation rules, request-to-query shaping,
response composition, anything that's meaningful for that entity but not
meaningful for anything else.

This keeps domain concerns local. Adding `publisher` means creating
`internal/publishers/` and `internal/database/publishers/` — you don't touch
a shared `handlers` package, a shared `services` package, and a shared
`models` package on the way (see [Adding a new entity](adding-an-entity.md)
for the full walkthrough). And when you delete a domain, everything that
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

## Adaptable for both OpenAPI and RPC

The same wiring supports both transport styles from one binary. `internal/health/`
implements a ConnectRPC handler; `internal/books/` implements an
oapi-codegen `ServerInterface`. Both are registered on the same
`http.NewServeMux()` in `runner.go`, and the whole thing is served behind
`h2c` so ConnectRPC's HTTP/2 requirement and plain REST can share a port.

Adding a new RPC service or a new REST API is the same shape of change:
describe it under `api/`, generate the server stub, put the implementation
under `internal/<name>/`, register it in `runner.go`. The mux is the
integration point.

## Configuration via yamlcfg

Configuration is loaded from YAML using
[yamlcfg](https://github.com/aranw/yamlcfg), which wraps
[go.yaml.in/yaml/v4](https://go.yaml.in/yaml/v4) and adds two things the raw
library doesn't provide: `${VAR:default}` environment variable expansion in
YAML values, and automatic `Validate() error` calling after unmarshal.

The alternative — reading environment variables directly or using a library
like Viper — creates a configuration surface that's split across env vars,
flags, files, and remote stores. yamlcfg keeps one authoritative file that
documents every knob, with env var expansion only for secrets and
environment-specific values. The YAML file in version control is the complete
picture of what the app can be configured with; `${VAR}` references make it
clear at a glance which values must come from the environment.

See [configuration.md](configuration.md) for usage details.

## Layering rules

The layering is enforced by naming and package boundaries:

1. **`internal/database/<entity>/` = data access, called `Service`.** Its
   job is to coordinate SQL queries and convert `sqlc`-generated row structs
   into plain domain types.
2. **`internal/<name>/` = transport + domain-specific logic.** Handlers
   implement the generated server interface (OpenAPI `ServerInterface` or
   ConnectRPC handler interface) and convert the data-access Service's
   domain types into API types. `sqlc` types never leak across this
   boundary.
3. **`internal/cmd/server/runner.go` wires everything by hand.** No wire,
   no fx, no DI framework. The order is fixed: logger → config → Postgres →
   data-access services → handlers → mux → h2c server → graceful shutdown.
   See [Server lifecycle and graceful shutdown](lifecycle.md) for how the
   serve/shutdown pair is composed.
4. **API schemas live under `api/`; generated code lives under
   `apigen/` or `internal/database/pgdb/dbgen/`.** Generated code is
   committed.
