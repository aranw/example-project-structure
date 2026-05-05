# Extending this layout

This repo is deliberately bare — no observability, no middleware, no auth.
The layout leaves obvious places for those things when a real service needs
them.

## Observability (`internal/o11y`)

The example logs with plain `log/slog` JSON and nothing else. If you want
tracing and structured telemetry, the natural place is a new `internal/o11y`
package:

- It would own OpenTelemetry setup — exporter config from YAML, trace
  provider, meter provider, and a `slog` handler that bridges to OTel logs.
- Add an `O11y` field to `Config` in `config.go`, then in `etc/bookstore.yaml`
  use `${VAR:default}` for the exporter endpoint so it works locally without
  extra env vars:
  ```yaml
  o11y:
    endpoint: "${OTEL_ENDPOINT:http://localhost:4317}"
  ```
- `runner.go` would call `o11y.Init(ctx, cfg.O11y)` early (before Postgres)
  and slot its shutdown into the
  [teardown sequence](lifecycle.md#extending-the-shutdown-sequence) — last,
  since everything else logs/spans into it while winding down.
- Packages that do meaningful work would declare a package-scoped tracer,
  e.g. `var tracer = o11y.Tracer()` at the top of `internal/books/handler.go`
  and `internal/database/books/service.go`, and span the important entry
  points.

Nothing else in the layout has to change to accommodate this — `runner.go`
is the single seam where it gets wired in.

See [configuration.md](configuration.md) for how config loading and
environment variable expansion works.
