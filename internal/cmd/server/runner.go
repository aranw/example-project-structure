package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/sourcegraph/conc/pool"
	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"

	bookshandler "github.com/aranw/example-project-structure/internal/books"
	booksdb "github.com/aranw/example-project-structure/internal/database/books"
	"github.com/aranw/example-project-structure/internal/database/pgdb"
	healthsvc "github.com/aranw/example-project-structure/internal/health"
	booksv1 "github.com/aranw/example-project-structure/pkg/gen/api/books/v1"
	"github.com/aranw/example-project-structure/pkg/gen/api/health/v1/healthv1connect"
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

	mux := http.NewServeMux()

	healthPath, healthH := healthv1connect.NewHealthServiceHandler(healthHandler)
	mux.Handle(healthPath, healthH)

	booksv1.HandlerFromMux(booksHandler, mux)

	addr := r.Config.Server.Addr()
	srv := &http.Server{
		Addr:              addr,
		Handler:           h2c.NewHandler(mux, &http2.Server{}),
		ReadHeaderTimeout: 10 * time.Second,
	}

	logger.Info("server starting", slog.String("addr", addr))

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

	if err := p.Wait(); err != nil {
		return err
	}
	logger.Info("server stopped")
	return nil
}
