package main

import (
	"context"
	"encoding/json"
	"flag"
	"log/slog"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	platformcdc "lms.local/platform/internal/platform/cdc"
	"lms.local/platform/internal/platform/config"
)

func main() {
	requireCapture := flag.Bool("require-capture", true, "require a live capture worker heartbeat")
	captureMaxAge := flag.Duration("capture-max-age", 30*time.Second, "maximum capture heartbeat age")
	applyMaxAge := flag.Duration("apply-max-age", 5*time.Minute, "maximum last apply success age while backlog exists")
	backlogMaxEvents := flag.Int64("backlog-max-events", 0, "maximum unapplied events")
	backlogMaxAge := flag.Duration("backlog-max-age", 2*time.Minute, "maximum age of an unapplied event")
	flag.Parse()
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, config.Load().PostgresURL)
	if err != nil {
		logger.Error("open PostgreSQL for CDC watchdog")
		os.Exit(1)
	}
	defer pool.Close()
	report, err := platformcdc.CheckHealth(ctx, pool, platformcdc.HealthThresholds{
		RequireCapture: *requireCapture, CaptureMaxAge: *captureMaxAge, ApplyMaxAge: *applyMaxAge,
		BacklogMaxEvents: *backlogMaxEvents, BacklogMaxAge: *backlogMaxAge,
	}, time.Now().UTC())
	if err != nil {
		logger.Error("CDC watchdog failed", "error", err)
		os.Exit(1)
	}
	_ = json.NewEncoder(os.Stdout).Encode(report)
	if !report.Healthy {
		os.Exit(2)
	}
}
