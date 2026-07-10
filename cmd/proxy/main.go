// Command proxy runs the reverse proxy server.
package main

import (
	"context"
	"flag"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"reverseproxy/internal/app"
	"reverseproxy/internal/config"
)

const shutdownTimeout = 10 * time.Second

func main() {
	cfgPath := flag.String("config", "routes.yaml", "path to routes config file")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		logger.Error("config load failed", "err", err)
		os.Exit(1)
	}

	srv, err := app.BuildServer(cfg, logger)
	if err != nil {
		logger.Error("server build failed", "err", err)
		os.Exit(1)
	}

	ln, err := net.Listen("tcp", cfg.Server.ListenAddr)
	if err != nil {
		logger.Error("listen failed", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := app.Serve(ctx, ln, srv, logger, shutdownTimeout); err != nil {
		logger.Error("server exited with error", "err", err)
		os.Exit(1)
	}
}
