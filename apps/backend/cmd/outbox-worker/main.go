package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"

	"lms.local/platform/internal/platform/config"
	"lms.local/platform/internal/platform/dependencies"
	"lms.local/platform/internal/platform/outbox"
)

func main() {
	cfg := config.Load()
	once := flag.Bool("once", false, "process one available batch and exit")
	batch := flag.Int("batch", 100, "maximum number of events claimed per batch")
	interval := flag.Duration("interval", time.Second, "idle polling interval")
	lease := flag.Duration("lease", 2*time.Minute, "delivery lease before another worker may reclaim an event")
	maxAttempts := flag.Int("max-attempts", 12, "attempts before an event enters terminal failure")
	stream := flag.String("stream", cfg.OutboxEventStream, "durable Redis stream name")
	streamMaxLength := flag.Int64("stream-max-length", 100000, "approximate maximum Redis stream length")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	if *batch < 1 || *batch > 500 || *interval < 100*time.Millisecond || *lease < time.Second || *maxAttempts < 1 || *maxAttempts > 100 || strings.TrimSpace(*stream) == "" || *streamMaxLength < 1000 {
		logger.Error("outbox worker configuration is invalid")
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

	publisher, err := outbox.NewRedisStreamPublisher(resources.Redis(), *stream, *streamMaxLength)
	if err != nil {
		logger.Error("outbox publisher configuration is invalid")
		os.Exit(2)
	}
	workerID := "outbox-" + uuid.NewString()
	worker, err := outbox.NewWorker(outbox.NewPostgresRepository(resources.Postgres()), publisher, workerID, *lease, *maxAttempts)
	if err != nil {
		logger.Error("outbox worker configuration is invalid")
		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	run := func() bool {
		result, runErr := worker.RunBatch(ctx, *batch)
		if runErr != nil {
			logger.Error("outbox batch failed", "error", runErr)
			return false
		}
		if result.Claimed > 0 {
			logger.Info("outbox batch completed", "claimed", result.Claimed, "published", result.Published, "retried", result.Retried, "failed", result.Failed)
		}
		return result.Claimed == *batch
	}

	if *once {
		if !run() {
			return
		}
		return
	}

	logger.Info("outbox worker started", "worker_id", workerID, "stream", *stream)
	ticker := time.NewTicker(*interval)
	defer ticker.Stop()
	for {
		for run() {
			if ctx.Err() != nil {
				logger.Info("outbox worker stopped")
				return
			}
		}
		select {
		case <-ctx.Done():
			logger.Info("outbox worker stopped")
			return
		case <-ticker.C:
		}
	}
}
