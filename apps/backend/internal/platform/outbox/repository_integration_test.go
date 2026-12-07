package outbox

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresRepositoryLeasesRetriesAndPublishesExactlyOnce(t *testing.T) {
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

	eventID := uuid.NewString()
	if _, err := pool.Exec(ctx, `INSERT INTO platform.outbox_events(id,aggregate_type,aggregate_id,event_type,payload,metadata,occurred_at) VALUES($1::uuid,'qa_outbox',$1,'QAOutboxPublished','{"value":1}'::jsonb,'{"contains_private_data":false}'::jsonb,'2000-01-01T00:00:00Z')`, eventID); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE id=$1::uuid`, eventID)
	}()

	repository := NewPostgresRepository(pool)
	claimed, err := repository.Claim(ctx, "worker-a", 1, time.Minute)
	if err != nil || len(claimed) != 1 || claimed[0].ID != eventID || claimed[0].Attempts != 1 {
		t.Fatalf("first claim=%#v err=%v", claimed, err)
	}
	var lockedBy string
	if err := pool.QueryRow(ctx, `SELECT locked_by FROM platform.outbox_events WHERE id=$1::uuid`, eventID).Scan(&lockedBy); err != nil || lockedBy != "worker-a" {
		t.Fatalf("locked_by=%s err=%v", lockedBy, err)
	}
	if err := repository.MarkFailed(ctx, eventID, "worker-a", "temporary\ntransport failure", time.Second, false); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE platform.outbox_events SET next_attempt_at='2000-01-01T00:00:01Z' WHERE id=$1::uuid`, eventID); err != nil {
		t.Fatal(err)
	}
	claimed, err = repository.Claim(ctx, "worker-b", 1, time.Minute)
	if err != nil || len(claimed) != 1 || claimed[0].Attempts != 2 {
		t.Fatalf("retry claim=%#v err=%v", claimed, err)
	}
	if err := repository.MarkPublished(ctx, eventID, "worker-a"); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("foreign lease publication err=%v", err)
	}
	if err := repository.MarkPublished(ctx, eventID, "worker-b"); err != nil {
		t.Fatal(err)
	}
	var published bool
	var attempts int
	var lastError *string
	if err := pool.QueryRow(ctx, `SELECT published_at IS NOT NULL,attempts,last_error FROM platform.outbox_events WHERE id=$1::uuid`, eventID).Scan(&published, &attempts, &lastError); err != nil {
		t.Fatal(err)
	}
	if !published || attempts != 2 || lastError != nil {
		t.Fatalf("published=%t attempts=%d last_error=%v", published, attempts, lastError)
	}
}
