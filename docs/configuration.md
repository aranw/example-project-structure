# Configuration

This project uses [yamlcfg](https://github.com/aranw/yamlcfg) for loading
application configuration.

## Why yamlcfg?

Not every configuration value needs to be an environment variable. Database
pool sizes, timeouts, and other stable settings are better expressed as static
YAML values that live in version control alongside the code. But secrets and
environment-specific values (database URLs, API keys, listen addresses) still
need to come from the environment.

yamlcfg lets you combine both in a single config file — static values that
rarely change sit next to `${VAR}` references that get resolved at startup.
This means:

- **Fewer environment variables to manage** — only secrets and
  environment-specific values need them.
- **Sensible defaults via `${VAR:default}` syntax** — development works
  out of the box without setting anything.
- **A single file that documents the full configuration surface** — one
  place to see every knob the application exposes.

The previous approach used `gopkg.in/yaml.v3` directly with manual file
reading. yamlcfg wraps [go.yaml.in/yaml/v4](https://go.yaml.in/yaml/v4) and
adds environment variable expansion and automatic struct validation, removing
that boilerplate.

## How it works

### Loading config

`LoadConfig(path)` in `internal/cmd/server/config.go` calls
`yamlcfg.Parse[Config](path)`, which:

1. Reads the YAML file from disk.
2. Expands `${VAR}` and `${VAR:default}` references against the process
   environment.
3. Unmarshals the result into the `Config` struct.
4. Calls `Config.Validate()` automatically (because the struct implements
   `Validate() error`).

### Environment variable syntax

yamlcfg expands environment variables in YAML values using `${VAR}` syntax.
Default values are supported with `${VAR:default}`:

```yaml
server:
  host: "${SERVER_HOST:0.0.0.0}"
  port: "${SERVER_PORT:8080}"

database:
  url: "${DATABASE_URL:postgres://localhost/mydb}"
```

Variables can also appear within larger strings:

```yaml
database:
  url: "host=${DB_HOST:localhost} port=${DB_PORT:5432} dbname=${DB_NAME:myapp}"
```

Note: bare `$VAR` references (without braces) are treated as literal strings
and are **not** expanded.

### Validation

The `Config` struct implements `Validate() error`, which yamlcfg calls
automatically after unmarshalling. Validation applies defaults for optional
fields and returns an error for required ones:

```go
func (c *Config) Validate() error {
    if c.Server.Host == "" {
        c.Server.Host = "0.0.0.0"
    }
    if c.Database.URL == "" {
        return errors.New("database.url is required")
    }
    return nil
}
```

This keeps defaults close to the struct definition while ensuring required
values are never silently empty.

## Example config file

See [`etc/bookstore.yaml`](../etc/bookstore.yaml) for the full example. In
development, the defaults are sufficient — no environment variables need to
be set. In production, override the sensitive values:

```sh
export DATABASE_URL="postgres://prod-user:secret@prod-host:5432/bookstore"
./bookstore server -c etc/bookstore.yaml
```

## Extending the config

To add a new config section:

1. Add a struct field to `Config` in `internal/cmd/server/config.go` with a
   `yaml:"..."` tag.
2. Add validation logic in `Validate()` if the new field has constraints.
3. Add the corresponding YAML to `etc/bookstore.yaml` with sensible defaults
   (use `${VAR:default}` for environment-specific values).
4. Wire the new values in `runner.go`.

See [extending.md](extending.md) for how new sections integrate with the
server lifecycle.
