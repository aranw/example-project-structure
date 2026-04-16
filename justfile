name := "bookstore"
version := `git describe --tags --always --dirty 2>/dev/null || echo "dev"`
ldflags := "-X main.Name=" + name + " -X main.Version=" + version

default:
    @just --list

generate: generate-api generate-openapi generate-sql

generate-api:
    buf generate

generate-openapi:
    @find api -name 'oapi-codegen.yaml' -print0 | while IFS= read -r -d '' config; do \
        spec="$(dirname "$config")/openapi.yaml"; \
        go run github.com/oapi-codegen/oapi-codegen-exp/experimental/cmd/oapi-codegen -config "$config" "$spec"; \
    done

generate-sql:
    sqlc generate

run:
    go run ./cmd/{{ name }} server --config etc/{{ name }}.yaml

db-up:
    docker compose up -d postgres

db-down:
    docker compose down

seed:
    docker compose exec -T postgres psql -U postgres -d bookstore < etc/seed.sql

test:
    go test ./...

test-coverage:
    go test -coverprofile=coverage.out ./...
    go tool cover -html=coverage.out -o coverage.html

build:
    CGO_ENABLED=0 go build -ldflags "{{ ldflags }}" -o bin/{{ name }} ./cmd/{{ name }}

build-linux:
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags "{{ ldflags }}" -o bin/{{ name }}-linux-amd64 ./cmd/{{ name }}

clean:
    rm -rf bin/ coverage.*
