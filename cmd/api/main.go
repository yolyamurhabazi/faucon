package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"lms.local/platform/internal/platform/config"
	"lms.local/platform/internal/platform/dependencies"
	platformhttp "lms.local/platform/internal/platform/httpserver"
)

func main() {
	cfg := config.Load()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: cfg.LogLevel,
	}))

	dependencyContext, dependencyCancel := context.WithTimeout(context.Background(), 10*time.Second)
	resources, err := dependencies.Open(dependencyContext, cfg)
	dependencyCancel()
	if err != nil {
		logger.Error("platform dependencies unavailable", "error", err)
		os.Exit(1)
	}
	defer resources.Close()

	logger.Info("platform dependencies ready", "postgres", "ready", "redis", "ready")
	server := platformhttp.New(cfg, logger, resources)

	shutdownContext, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serverError := make(chan error, 1)
	go func() {
		logger.Info("api server starting", "address", cfg.HTTPAddress, "environment", cfg.Environment)
		serverError <- server.ListenAndServe()
	}()

	select {
	case err := <-serverError:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("api server stopped unexpectedly", "error", err)
			os.Exit(1)
		}
	case <-shutdownContext.Done():
		logger.Info("api server shutdown requested")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		logger.Error("api server graceful shutdown failed", "error", err)
		os.Exit(1)
	}

	logger.Info("api server stopped")
}
