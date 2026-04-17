// Package pgdbtest boots a throwaway Postgres via testcontainers-go and
// returns a connected *pgdb.Postgres with migrations already applied.
//
// The container is shared across tests in a single `go test` process; each
// call to New truncates the domain tables so tests see an empty database.
package pgdbtest

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/aranw/example-project-structure/internal/database/pgdb"
)

var (
	once   sync.Once
	shared *pgdb.Postgres
	admin  *pgxpool.Pool
	boot   error
)

// New returns a *pgdb.Postgres backed by a testcontainers Postgres.
// The container is booted lazily on first call and reused for the life of
// the test process.
func New(t testing.TB) *pgdb.Postgres {
	t.Helper()
	once.Do(startContainer)
	if boot != nil {
		t.Skipf("pgdbtest: postgres container unavailable: %v", boot)
	}
	truncate(t)
	return shared
}

// Exec runs raw SQL against the container — for seeding and assertions.
// Tests should use the *pgdb.Postgres returned from New for the code under
// test; this is just for setup and teardown plumbing.
func Exec(t testing.TB, sql string, args ...any) {
	t.Helper()
	if admin == nil {
		t.Fatal("pgdbtest: Exec called before New")
	}
	if _, err := admin.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("pgdbtest: exec %q: %v", sql, err)
	}
}

func startContainer() {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	c, err := tcpostgres.Run(ctx,
		"postgres:17-alpine",
		tcpostgres.WithDatabase("bookstore"),
		tcpostgres.WithUsername("postgres"),
		tcpostgres.WithPassword("postgres"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(60*time.Second),
		),
	)
	if err != nil {
		boot = fmt.Errorf("start container: %w", err)
		return
	}

	url, err := c.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		boot = fmt.Errorf("connection string: %w", err)
		return
	}

	pg, err := pgdb.NewPostgres(ctx, url, 1, 4)
	if err != nil {
		boot = fmt.Errorf("init pgdb: %w", err)
		return
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		boot = fmt.Errorf("admin pool: %w", err)
		return
	}
	shared = pg
	admin = pool
}

func truncate(t testing.TB) {
	t.Helper()
	_, err := admin.Exec(context.Background(), "TRUNCATE TABLE books, authors, genres RESTART IDENTITY CASCADE")
	if err != nil {
		t.Fatalf("pgdbtest: truncate: %v", err)
	}
}
