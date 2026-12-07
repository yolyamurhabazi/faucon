package operations

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type PostgresRepository struct {
	pool        *pgxpool.Pool
	redis       redis.UniversalClient
	eventStream string
}

func NewPostgresRepository(pool *pgxpool.Pool, redisClient redis.UniversalClient, eventStream string) *PostgresRepository {
	eventStream = strings.TrimSpace(eventStream)
	if eventStream == "" {
		eventStream = DefaultEventStream
	}
	return &PostgresRepository{pool: pool, redis: redisClient, eventStream: eventStream}
}

func (repository *PostgresRepository) Snapshot(ctx context.Context) (Snapshot, error) {
	startedAt := time.Now()
	result := Snapshot{GeneratedAt: time.Now().UTC()}
	err := repository.pool.QueryRow(ctx, `
SELECT
    COALESCE((SELECT MAX(version_id) FROM public.goose_db_version WHERE is_applied),0),
    pg_database_size(current_database()),
    (SELECT COUNT(*) FROM platform.outbox_events WHERE published_at IS NULL AND failed_at IS NULL),
    (SELECT COUNT(*) FROM platform.outbox_events WHERE failed_at IS NOT NULL),
    (SELECT COUNT(*) FROM platform.outbox_events WHERE published_at IS NULL AND failed_at IS NULL AND locked_at IS NOT NULL),
    COALESCE((SELECT GREATEST(0,EXTRACT(EPOCH FROM (CURRENT_TIMESTAMP-MIN(occurred_at)))::bigint) FROM platform.outbox_events WHERE published_at IS NULL AND failed_at IS NULL),0),
    COALESCE((SELECT MAX(attempts)::bigint FROM platform.outbox_events),0),
    (SELECT COUNT(*) FROM commerce.payment_webhook_events WHERE processing_status='received'),
    (SELECT COUNT(*) FROM commerce.payment_webhook_events WHERE processing_status='failed'),
    (SELECT COUNT(*) FROM commerce.payment_reconciliation_runs WHERE status='review_required'),
    (SELECT COUNT(*) FROM commerce.payout_requests WHERE status='requested'),
    (SELECT COUNT(*) FROM platform.idempotency_keys WHERE expires_at<CURRENT_TIMESTAMP)
`).Scan(
		&result.Database.MigrationVersion,
		&result.Database.SizeBytes,
		&result.Outbox.Pending,
		&result.Outbox.Failed,
		&result.Outbox.Locked,
		&result.Outbox.OldestPendingSeconds,
		&result.Outbox.MaximumAttempts,
		&result.Payments.WebhooksReceived,
		&result.Payments.WebhooksFailed,
		&result.Payments.ReconciliationsRequiringReview,
		&result.Payments.PayoutsRequested,
		&result.Maintenance.ExpiredIdempotencyKeys,
	)
	if err != nil {
		return Snapshot{}, fmt.Errorf("read operational health aggregates: %w", err)
	}

	poolStats := repository.pool.Stat()
	result.Database.Status = "ready"
	result.Database.LatencyMS = time.Since(startedAt).Milliseconds()
	result.Database.OpenConnections = poolStats.TotalConns()
	result.Database.InUseConnections = poolStats.AcquiredConns()
	result.Database.IdleConnections = poolStats.IdleConns()

	result.Redis.Status = "unavailable"
	if repository.redis != nil {
		redisStartedAt := time.Now()
		if err := repository.redis.Ping(ctx).Err(); err == nil {
			result.Redis.Status = "ready"
			result.Redis.LatencyMS = time.Since(redisStartedAt).Milliseconds()
			if length, streamErr := repository.redis.XLen(ctx, repository.eventStream).Result(); streamErr == nil {
				result.Redis.EventStreamLength = length
			} else {
				result.Redis.Status = "degraded"
			}
		}
	}

	result.Status = operationalStatus(result)
	return result, nil
}

func operationalStatus(snapshot Snapshot) string {
	if snapshot.Database.Status != "ready" || snapshot.Redis.Status == "unavailable" {
		return "degraded"
	}
	if snapshot.Redis.Status == "degraded" || snapshot.Outbox.Failed > 0 || snapshot.Outbox.OldestPendingSeconds > 300 || snapshot.Payments.WebhooksFailed > 0 || snapshot.Payments.ReconciliationsRequiringReview > 0 || snapshot.Maintenance.ExpiredIdempotencyKeys > 0 {
		return "attention"
	}
	return "healthy"
}
