// Package app wires the config, router, and proxy handler into a runnable
// http.Server with graceful shutdown.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"reverseproxy/internal/config"
	"reverseproxy/internal/proxy"
	"reverseproxy/internal/router"
)

// BuildServer builds an http.Server serving the reverse proxy handler
// described by cfg. It does not start listening.
func BuildServer(cfg *config.Config, logger *slog.Logger) (*http.Server, error) {
	r, err := router.New(cfg)
	if err != nil {
		return nil, fmt.Errorf("app: build router: %w", err)
	}

	handler := proxy.NewHandler(r, logger)

	return &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: time.Duration(cfg.Server.ReadHeaderTimeout),
		ReadTimeout:       time.Duration(cfg.Server.ReadTimeout),
		WriteTimeout:      time.Duration(cfg.Server.WriteTimeout),
		IdleTimeout:       time.Duration(cfg.Server.IdleTimeout),
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}, nil
}

// Serve runs srv.Serve(ln) until ctx is canceled, then gracefully drains
// in-flight requests (bounded by shutdownTimeout) before returning.
func Serve(ctx context.Context, ln net.Listener, srv *http.Server, logger *slog.Logger, shutdownTimeout time.Duration) error {
	errCh := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", ln.Addr().String())
		errCh <- srv.Serve(ln)
	}()

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		logger.Info("shutdown signal received")
		shutCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(shutCtx); err != nil {
			return fmt.Errorf("app: graceful shutdown: %w", err)
		}
		<-errCh // wait for Serve to actually return
		logger.Info("shutdown complete")
		return nil
	}
}
