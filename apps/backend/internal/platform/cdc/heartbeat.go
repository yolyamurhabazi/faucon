package cdc

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type HeartbeatStore struct {
	pool *pgxpool.Pool
}

func NewHeartbeatStore(pool *pgxpool.Pool) *HeartbeatStore {
	return &HeartbeatStore{pool: pool}
}

func WorkerName(kind string) string {
	host, err := os.Hostname()
	if err != nil || strings.TrimSpace(host) == "" {
		host = "unknown-host"
	}
	return fmt.Sprintf("%s:%s:%d", kind, host, os.Getpid())
}

func (store *HeartbeatStore) Start(ctx context.Context, workerName, workerKind, runID string, details map[string]any) error {
	payload, err := safeDetails(details)
	if err != nil {
		return err
	}
	_, err = store.pool.Exec(ctx, `INSERT INTO migration.cdc_worker_heartbeats(
worker_name,worker_kind,run_id,status,process_id,started_at,heartbeat_at,last_success_at,stopped_at,details)
VALUES($1,$2,$3::uuid,'starting',$4,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,NULL,NULL,$5::jsonb)
ON CONFLICT(worker_name) DO UPDATE SET worker_kind=EXCLUDED.worker_kind,run_id=EXCLUDED.run_id,
status='starting',process_id=EXCLUDED.process_id,started_at=CURRENT_TIMESTAMP,
heartbeat_at=CURRENT_TIMESTAMP,last_success_at=NULL,stopped_at=NULL,details=EXCLUDED.details`,
		workerName, workerKind, runID, os.Getpid(), payload)
	if err != nil {
		return fmt.Errorf("start CDC heartbeat: %w", err)
	}
	return nil
}

func (store *HeartbeatStore) Beat(ctx context.Context, workerName string, success bool, details map[string]any) error {
	payload, err := safeDetails(details)
	if err != nil {
		return err
	}
	result, err := store.pool.Exec(ctx, `UPDATE migration.cdc_worker_heartbeats
SET status='healthy',heartbeat_at=CURRENT_TIMESTAMP,
last_success_at=CASE WHEN $2 THEN CURRENT_TIMESTAMP ELSE last_success_at END,
details=details||$3::jsonb WHERE worker_name=$1 AND stopped_at IS NULL`, workerName, success, payload)
	if err != nil {
		return fmt.Errorf("update CDC heartbeat: %w", err)
	}
	if result.RowsAffected() != 1 {
		return fmt.Errorf("CDC heartbeat %s is not active", workerName)
	}
	return nil
}

func (store *HeartbeatStore) Finish(ctx context.Context, workerName, status string, details map[string]any) error {
	if status != "stopped" && status != "failed" {
		return fmt.Errorf("invalid CDC terminal status %q", status)
	}
	payload, err := safeDetails(details)
	if err != nil {
		return err
	}
	_, err = store.pool.Exec(ctx, `UPDATE migration.cdc_worker_heartbeats SET status=$2,
heartbeat_at=CURRENT_TIMESTAMP,stopped_at=CURRENT_TIMESTAMP,details=details||$3::jsonb
WHERE worker_name=$1`, workerName, status, payload)
	return err
}

func (store *HeartbeatStore) Pulse(ctx context.Context, workerName string, every time.Duration, details map[string]any) {
	if every <= 0 {
		every = 10 * time.Second
	}
	_ = store.Beat(ctx, workerName, false, details)
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			beatCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			_ = store.Beat(beatCtx, workerName, false, details)
			cancel()
		}
	}
}

func safeDetails(details map[string]any) ([]byte, error) {
	if details == nil {
		details = map[string]any{}
	}
	for key := range details {
		lower := strings.ToLower(key)
		if strings.Contains(lower, "password") || strings.Contains(lower, "secret") || strings.Contains(lower, "payload") || strings.Contains(lower, "credential") {
			return nil, fmt.Errorf("CDC heartbeat detail %q is sensitive", key)
		}
	}
	payload, err := json.Marshal(details)
	if err != nil {
		return nil, fmt.Errorf("encode CDC heartbeat details: %w", err)
	}
	return payload, nil
}
