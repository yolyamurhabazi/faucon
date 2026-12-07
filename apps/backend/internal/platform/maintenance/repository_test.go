package maintenance

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPruneExpiredIdempotencyIsBoundedAndAudited(t *testing.T) {
	databaseURL := os.Getenv("LMS_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("LMS_TEST_POSTGRES_URL is not configured")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	scope := "qa-maintenance-" + uuid.NewString()
	for index, expiry := range []string{"CURRENT_TIMESTAMP-INTERVAL '3 days'", "CURRENT_TIMESTAMP-INTERVAL '2 days'", "CURRENT_TIMESTAMP-INTERVAL '1 hour'"} {
		if _, err := pool.Exec(ctx, `INSERT INTO platform.idempotency_keys(scope,idempotency_key,request_hash,expires_at) VALUES($1,$2,repeat('a',64),`+expiry+`)`, scope, uuid.NewString()+string(rune('a'+index))); err != nil {
			t.Fatal(err)
		}
	}
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.idempotency_keys WHERE scope=$1`, scope)
	}()

	deleted, err := NewPostgresRepository(pool).PruneExpiredIdempotency(ctx, 10_000, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if deleted < 2 {
		t.Fatalf("deleted=%d, want at least the two isolated expired rows", deleted)
	}
	var remaining int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM platform.idempotency_keys WHERE scope=$1`, scope).Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	var auditID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM platform.audit_events WHERE actor_type='system' AND action='platform.idempotency.pruned' AND changes->>'deleted_count'=($1::bigint)::text AND context->>'contains_private_data'='false' AND occurred_at>CURRENT_TIMESTAMP-INTERVAL '5 minutes' ORDER BY occurred_at DESC LIMIT 1`, deleted).Scan(&auditID); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.audit_events WHERE id=$1::uuid`, auditID)
	}()
	if remaining != 1 || auditID == "" {
		t.Fatalf("remaining=%d audit_id=%q", remaining, auditID)
	}
}

func TestPruneExpiredIdempotencyRejectsUnsafeConfiguration(t *testing.T) {
	repository := &PostgresRepository{}
	if _, err := repository.PruneExpiredIdempotency(context.Background(), 0, 24*time.Hour); err == nil {
		t.Fatal("expected invalid batch rejection")
	}
	if _, err := repository.PruneExpiredIdempotency(context.Background(), 1, time.Minute); err == nil {
		t.Fatal("expected unsafe grace rejection")
	}
}
