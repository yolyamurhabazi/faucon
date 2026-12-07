package cdc

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type HealthThresholds struct {
	RequireCapture   bool
	CaptureMaxAge    time.Duration
	ApplyMaxAge      time.Duration
	BacklogMaxEvents int64
	BacklogMaxAge    time.Duration
}

type HealthReport struct {
	SchemaVersion          int        `json:"schema_version"`
	CheckedAt              time.Time  `json:"checked_at"`
	Healthy                bool       `json:"healthy"`
	RunID                  string     `json:"run_id"`
	CaptureWorker          string     `json:"capture_worker,omitempty"`
	CaptureStatus          string     `json:"capture_status,omitempty"`
	CaptureHeartbeatAt     *time.Time `json:"capture_heartbeat_at,omitempty"`
	CaptureHeartbeatAgeSec *int64     `json:"capture_heartbeat_age_seconds,omitempty"`
	LastApplySuccessAt     *time.Time `json:"last_apply_success_at,omitempty"`
	CheckpointFile         string     `json:"checkpoint_file"`
	CheckpointPosition     int64      `json:"checkpoint_position"`
	CheckpointUpdatedAt    time.Time  `json:"checkpoint_updated_at"`
	BacklogEvents          int64      `json:"backlog_events"`
	BacklogTransactions    int64      `json:"backlog_transactions"`
	OldestBacklogAgeSec    int64      `json:"oldest_backlog_age_seconds"`
	OpenApplyFailures      int64      `json:"open_apply_failures"`
	UnreviewedSchemaEvents int64      `json:"unreviewed_schema_events"`
	Reasons                []string   `json:"reasons"`
}

func CheckHealth(ctx context.Context, pool *pgxpool.Pool, thresholds HealthThresholds, now time.Time) (HealthReport, error) {
	if thresholds.CaptureMaxAge <= 0 {
		thresholds.CaptureMaxAge = 30 * time.Second
	}
	if thresholds.ApplyMaxAge <= 0 {
		thresholds.ApplyMaxAge = 5 * time.Minute
	}
	if thresholds.BacklogMaxAge <= 0 {
		thresholds.BacklogMaxAge = 2 * time.Minute
	}
	if thresholds.BacklogMaxEvents < 0 {
		return HealthReport{}, errors.New("CDC backlog threshold cannot be negative")
	}
	report := HealthReport{SchemaVersion: 1, CheckedAt: now.UTC(), Healthy: true}
	if err := pool.QueryRow(ctx, `SELECT id::text FROM migration.runs WHERE status='reconciled' ORDER BY started_at DESC LIMIT 1`).Scan(&report.RunID); err != nil {
		return HealthReport{}, fmt.Errorf("select CDC migration run: %w", err)
	}
	if err := pool.QueryRow(ctx, `SELECT source_file,source_position,updated_at
FROM migration.delta_checkpoints WHERE run_id=$1::uuid AND stream_name='mysql-primary'`, report.RunID).Scan(
		&report.CheckpointFile, &report.CheckpointPosition, &report.CheckpointUpdatedAt,
	); err != nil {
		return HealthReport{}, fmt.Errorf("read CDC checkpoint: %w", err)
	}

	var captureAt time.Time
	err := pool.QueryRow(ctx, `SELECT worker_name,status,heartbeat_at FROM migration.cdc_worker_heartbeats
WHERE run_id=$1::uuid AND worker_kind='capture' ORDER BY heartbeat_at DESC LIMIT 1`, report.RunID).Scan(
		&report.CaptureWorker, &report.CaptureStatus, &captureAt,
	)
	if err == nil {
		captureAt = captureAt.UTC()
		report.CaptureHeartbeatAt = &captureAt
		age := max(int64(0), int64(now.Sub(captureAt).Seconds()))
		report.CaptureHeartbeatAgeSec = &age
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return HealthReport{}, fmt.Errorf("read CDC capture heartbeat: %w", err)
	}
	var applyAt time.Time
	err = pool.QueryRow(ctx, `SELECT last_success_at FROM migration.cdc_worker_heartbeats
WHERE run_id=$1::uuid AND worker_kind='apply' AND last_success_at IS NOT NULL
ORDER BY last_success_at DESC LIMIT 1`, report.RunID).Scan(&applyAt)
	if err == nil {
		applyAt = applyAt.UTC()
		report.LastApplySuccessAt = &applyAt
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return HealthReport{}, fmt.Errorf("read CDC apply heartbeat: %w", err)
	}

	if err := pool.QueryRow(ctx, `SELECT
count(*) FILTER(WHERE applied_at IS NULL),
count(DISTINCT transaction_id) FILTER(WHERE applied_at IS NULL),
COALESCE(EXTRACT(EPOCH FROM ($2::timestamptz-min(captured_at) FILTER(WHERE applied_at IS NULL)))::bigint,0),
(SELECT count(*) FROM migration.delta_apply_failures WHERE run_id=$1::uuid AND resolved_at IS NULL),
(SELECT count(*) FROM migration.delta_schema_events WHERE run_id=$1::uuid AND reviewed_at IS NULL)
FROM migration.delta_events WHERE run_id=$1::uuid`, report.RunID, now).Scan(
		&report.BacklogEvents, &report.BacklogTransactions, &report.OldestBacklogAgeSec,
		&report.OpenApplyFailures, &report.UnreviewedSchemaEvents,
	); err != nil {
		return HealthReport{}, fmt.Errorf("read CDC backlog health: %w", err)
	}

	if thresholds.RequireCapture && (report.CaptureHeartbeatAt == nil || report.CaptureStatus != "healthy" || *report.CaptureHeartbeatAgeSec > int64(thresholds.CaptureMaxAge.Seconds())) {
		report.Reasons = append(report.Reasons, "capture_worker_unhealthy")
	}
	if report.BacklogEvents > thresholds.BacklogMaxEvents {
		report.Reasons = append(report.Reasons, "backlog_event_limit_exceeded")
	}
	if report.BacklogEvents > 0 && report.OldestBacklogAgeSec > int64(thresholds.BacklogMaxAge.Seconds()) {
		report.Reasons = append(report.Reasons, "backlog_age_limit_exceeded")
	}
	if report.BacklogEvents > 0 && (report.LastApplySuccessAt == nil || now.Sub(*report.LastApplySuccessAt) > thresholds.ApplyMaxAge) {
		report.Reasons = append(report.Reasons, "apply_worker_stale")
	}
	if report.OpenApplyFailures > 0 {
		report.Reasons = append(report.Reasons, "open_apply_failures")
	}
	if report.UnreviewedSchemaEvents > 0 {
		report.Reasons = append(report.Reasons, "unreviewed_schema_drift")
	}
	report.Healthy = len(report.Reasons) == 0
	return report, nil
}
