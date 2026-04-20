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
