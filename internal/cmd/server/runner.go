package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/sourcegraph/conc/pool"

	bookshandler "github.com/aranw/example-project-structure/internal/books"
	booksdb "github.com/aranw/example-project-structure/internal/database/books"
	"github.com/aranw/example-project-structure/internal/database/pgdb"
	healthsvc "github.com/aranw/example-project-structure/internal/health"
	nethttp "github.com/aranw/example-project-structure/internal/net/http"
	booksv1 "github.com/aranw/example-project-structure/apigen/books/v1"
	"github.com/aranw/example-project-structure/apigen/health/v1/healthv1connect"
)

type Runner struct {
	Config *Config
}

func NewRunner(cfg *Config) *Runner { return &Runner{Config: cfg} }

func (r *Runner) Run(ctx context.Context) error {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	if err := r.Config.Validate(); err != nil {
		return fmt.Errorf("invalid config: %w", err)
	}

	pg, err := pgdb.NewPostgres(ctx, r.Config.Database.URL, r.Config.Database.MinConns, r.Config.Database.MaxConns)
	if err != nil {
		return fmt.Errorf("init postgres: %w", err)
	}

	booksService := &booksdb.Service{Postgres: pg}

	booksHandler := bookshandler.NewHandler(booksService)
	healthHandler := healthsvc.NewService()

	webService := nethttp.New(nethttp.Config{Addr: r.Config.Server.Addr()}, logger)

	healthPath, healthH := healthv1connect.NewHealthServiceHandler(healthHandler)
	webService.AddHandler(healthPath, healthH)

	booksv1.HandlerFromMux(booksHandler, webService.Mux())

	p := pool.New().WithContext(ctx).WithCancelOnError()
	p.Go(webService.Run)

	p.Go(func(ctx context.Context) error {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), r.Config.Server.ShutdownTimeout)
		defer cancel()

		// Shutdown order is fixed: drain HTTP first so in-flight requests
		// can still reach Postgres, then close the pool. Collect every
		// failure so one late-stage error doesn't hide an earlier one.
		var errs []error

		if err := webService.Stop(shutdownCtx); err != nil {
			errs = append(errs, err)
		}

		logger.Info("closing database pool")
		pg.Close()

		return errors.Join(errs...)
	})

	if err := p.Wait(); err != nil {
		return err
	}
	logger.Info("server stopped")
	return nil
}
