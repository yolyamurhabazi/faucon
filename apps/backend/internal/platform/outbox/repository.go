package outbox

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (repository *PostgresRepository) Claim(ctx context.Context, workerID string, limit int, lease time.Duration) ([]Event, error) {
	workerID = strings.TrimSpace(workerID)
	if workerID == "" || limit < 1 || limit > 500 || lease < time.Second {
		return nil, fmt.Errorf("invalid outbox claim configuration")
	}
	rows, err := repository.pool.Query(ctx, `
WITH candidates AS (
    SELECT id
    FROM platform.outbox_events
    WHERE published_at IS NULL
      AND failed_at IS NULL
      AND COALESCE(next_attempt_at,occurred_at)<=CURRENT_TIMESTAMP
      AND (locked_at IS NULL OR locked_at<CURRENT_TIMESTAMP-($3*INTERVAL '1 second'))
    ORDER BY COALESCE(next_attempt_at,occurred_at),occurred_at,id
    FOR UPDATE SKIP LOCKED
    LIMIT $2
)
UPDATE platform.outbox_events event
SET locked_at=CURRENT_TIMESTAMP,locked_by=$1,attempts=event.attempts+1
FROM candidates
WHERE event.id=candidates.id
RETURNING event.id::text,event.aggregate_type,event.aggregate_id,event.event_type,event.payload,event.metadata,event.occurred_at,event.attempts`, workerID, limit, lease.Seconds())
	if err != nil {
		return nil, fmt.Errorf("claim outbox events: %w", err)
	}
	defer rows.Close()
	events := make([]Event, 0, limit)
	for rows.Next() {
		var event Event
		if err := rows.Scan(&event.ID, &event.AggregateType, &event.AggregateID, &event.EventType, &event.Payload, &event.Metadata, &event.OccurredAt, &event.Attempts); err != nil {
			return nil, fmt.Errorf("scan claimed outbox event: %w", err)
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate claimed outbox events: %w", err)
	}
	return events, nil
}

func (repository *PostgresRepository) MarkPublished(ctx context.Context, eventID, workerID string) error {
	result, err := repository.pool.Exec(ctx, `
UPDATE platform.outbox_events
SET published_at=CURRENT_TIMESTAMP,locked_at=NULL,locked_by=NULL,next_attempt_at=NULL,last_error=NULL
WHERE id=$1::uuid AND published_at IS NULL AND failed_at IS NULL AND locked_by=$2`, eventID, workerID)
	if err != nil {
		return fmt.Errorf("mark outbox event published: %w", err)
	}
	if result.RowsAffected() != 1 {
		return ErrLeaseLost
	}
	return nil
}

func (repository *PostgresRepository) MarkFailed(ctx context.Context, eventID, workerID, failure string, retryAfter time.Duration, terminal bool) error {
	failure = strings.TrimSpace(strings.NewReplacer("\r", " ", "\n", " ", "\x00", " ").Replace(failure))
	if len(failure) > 1000 {
		failure = failure[:1000]
	}
	if failure == "" {
		failure = "outbox publication failed"
	}
	var affected int64
	var err error
	if terminal {
		result, execErr := repository.pool.Exec(ctx, `
UPDATE platform.outbox_events
SET failed_at=CURRENT_TIMESTAMP,locked_at=NULL,locked_by=NULL,next_attempt_at=NULL,last_error=$3
WHERE id=$1::uuid AND published_at IS NULL AND failed_at IS NULL AND locked_by=$2`, eventID, workerID, failure)
		err, affected = execErr, result.RowsAffected()
	} else {
		if retryAfter < time.Second {
			retryAfter = time.Second
		}
		result, execErr := repository.pool.Exec(ctx, `
UPDATE platform.outbox_events
SET locked_at=NULL,locked_by=NULL,next_attempt_at=CURRENT_TIMESTAMP+($3*INTERVAL '1 second'),last_error=$4
WHERE id=$1::uuid AND published_at IS NULL AND failed_at IS NULL AND locked_by=$2`, eventID, workerID, retryAfter.Seconds(), failure)
		err, affected = execErr, result.RowsAffected()
	}
	if err != nil {
		return fmt.Errorf("record outbox publication failure: %w", err)
	}
	if affected != 1 {
		return ErrLeaseLost
	}
	return nil
}
