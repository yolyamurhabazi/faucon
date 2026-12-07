package maintenance

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository interface {
	PruneExpiredIdempotency(context.Context, int, time.Duration) (int64, error)
}

type PostgresRepository struct{ pool *pgxpool.Pool }

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

// PruneExpiredIdempotency removes only entries that have remained expired for
// the configured grace period. The batch is locked with SKIP LOCKED so several
// supervised workers can coexist without broad table locks.
func (repository *PostgresRepository) PruneExpiredIdempotency(ctx context.Context, batch int, grace time.Duration) (int64, error) {
	if batch < 1 || batch > 10_000 || grace < time.Hour {
		return 0, fmt.Errorf("invalid idempotency maintenance configuration")
	}
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return 0, fmt.Errorf("begin idempotency maintenance: %w", err)
	}
	defer tx.Rollback(ctx)

	result, err := tx.Exec(ctx, `
WITH candidates AS (
    SELECT scope,idempotency_key
    FROM platform.idempotency_keys
    WHERE expires_at<CURRENT_TIMESTAMP-($2*INTERVAL '1 second')
    ORDER BY expires_at,scope,idempotency_key
    FOR UPDATE SKIP LOCKED
    LIMIT $1
)
DELETE FROM platform.idempotency_keys target
USING candidates
WHERE target.scope=candidates.scope AND target.idempotency_key=candidates.idempotency_key`, batch, grace.Seconds())
	if err != nil {
		return 0, fmt.Errorf("prune expired idempotency keys: %w", err)
	}
	deleted := result.RowsAffected()
	if deleted > 0 {
		changes, _ := json.Marshal(map[string]any{"deleted_count": deleted, "grace_seconds": int64(grace.Seconds())})
		if _, err := tx.Exec(ctx, `INSERT INTO platform.audit_events(actor_type,action,resource_type,changes,context) VALUES('system','platform.idempotency.pruned','platform.idempotency_keys',$1::jsonb,'{"contains_private_data":false}'::jsonb)`, changes); err != nil {
			return 0, fmt.Errorf("audit idempotency maintenance: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit idempotency maintenance: %w", err)
	}
	return deleted, nil
}
