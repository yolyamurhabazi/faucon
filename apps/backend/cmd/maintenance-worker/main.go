package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"lms.local/platform/internal/platform/config"
	"lms.local/platform/internal/platform/dependencies"
	"lms.local/platform/internal/platform/maintenance"
)

func main() {
	once := flag.Bool("once", false, "run one bounded maintenance cycle and exit")
	batch := flag.Int("batch", 500, "maximum expired idempotency keys removed per transaction")
	interval := flag.Duration("interval", 5*time.Minute, "interval between maintenance cycles")
	grace := flag.Duration("idempotency-grace", 24*time.Hour, "minimum time a key must remain expired before removal")
	flag.Parse()

	cfg := config.Load()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	if *batch < 1 || *batch > 10_000 || *interval < time.Minute || *grace < time.Hour {
		logger.Error("maintenance worker configuration is invalid")
		os.Exit(2)
	}
	dependencyContext, cancelDependencies := context.WithTimeout(context.Background(), 10*time.Second)
	resources, err := dependencies.Open(dependencyContext, cfg)
	cancelDependencies()
	if err != nil {
		logger.Error("platform dependencies unavailable")
		os.Exit(1)
	}
	defer resources.Close()

	repository := maintenance.NewPostgresRepository(resources.Postgres())
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	run := func() (bool, error) {
		deleted, runErr := repository.PruneExpiredIdempotency(ctx, *batch, *grace)
		if runErr != nil {
			logger.Error("platform maintenance cycle failed", "error", runErr)
			return false, runErr
		}
		if deleted > 0 {
			logger.Info("platform maintenance cycle completed", "expired_idempotency_keys_deleted", deleted)
		}
		return deleted == int64(*batch), nil
	}
	if *once {
		if _, err := run(); err != nil {
			os.Exit(1)
		}
		return
	}

	logger.Info("platform maintenance worker started", "interval", interval.String(), "idempotency_grace", grace.String())
	ticker := time.NewTicker(*interval)
	defer ticker.Stop()
	for {
		for {
			more, err := run()
			if err != nil || !more {
				break
			}
			if ctx.Err() != nil {
				return
			}
		}
		select {
		case <-ctx.Done():
			logger.Info("platform maintenance worker stopped")
			return
		case <-ticker.C:
		}
	}
}
