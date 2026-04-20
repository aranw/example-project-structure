// Package http wraps the standard library's http.Server with the small
// amount of boilerplate this project needs in every binary: an h2c-wrapped
// mux, a Run/Stop pair shaped to drop into a conc/pool.Pool, and a
// constructor that takes its dependencies explicitly.
//
// The package is named "http" to mirror the stdlib's net/http; consumers
// should alias it on import (e.g. `nethttp "..."`).
package http

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"
)

const defaultReadHeaderTimeout = 10 * time.Second

type Config struct {
	Addr              string
	ReadHeaderTimeout time.Duration
}

type Server struct {
	srv    *http.Server
	mux    *http.ServeMux
	logger *slog.Logger
	addr   string
}

func New(cfg Config, logger *slog.Logger) *Server {
	if cfg.ReadHeaderTimeout == 0 {
		cfg.ReadHeaderTimeout = defaultReadHeaderTimeout
	}
	if logger == nil {
		logger = slog.Default()
	}

	mux := http.NewServeMux()
	return &Server{
		mux:    mux,
		logger: logger,
		addr:   cfg.Addr,
		srv: &http.Server{
			Addr:              cfg.Addr,
			Handler:           h2c.NewHandler(mux, &http2.Server{}),
			ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		},
	}
}

// Mux returns the underlying ServeMux. Use this for codegen registrars that
// take a *http.ServeMux directly (e.g. oapi-codegen's HandlerFromMux).
func (s *Server) Mux() *http.ServeMux { return s.mux }

// AddHandler registers a handler on the underlying mux. Convenience for the
// (path, handler) pairs returned by ConnectRPC's NewXxxServiceHandler.
func (s *Server) AddHandler(path string, h http.Handler) {
	s.mux.Handle(path, h)
}

// Run blocks until the server stops. It returns nil for the normal
// http.ErrServerClosed shutdown path so it can be passed straight to
// (*pool.ContextPool).Go without swallowing real errors.
func (s *Server) Run(ctx context.Context) error {
	s.logger.Info("http server starting", slog.String("addr", s.addr))
	err := s.srv.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}
	return nil
}

// Stop drains in-flight requests up to the deadline on ctx.
func (s *Server) Stop(ctx context.Context) error {
	s.logger.Info("http server shutting down")
	if err := s.srv.Shutdown(ctx); err != nil {
		return fmt.Errorf("http shutdown: %w", err)
	}
	return nil
}
