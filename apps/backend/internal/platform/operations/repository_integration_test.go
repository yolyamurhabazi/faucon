package operations

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

func TestOperationalSnapshotReadsRealDependencyAggregates(t *testing.T) {
	databaseURL := os.Getenv("LMS_TEST_POSTGRES_URL")
	redisAddress := os.Getenv("LMS_TEST_REDIS_ADDRESS")
	if databaseURL == "" || redisAddress == "" {
		t.Skip("LMS_TEST_POSTGRES_URL and LMS_TEST_REDIS_ADDRESS are required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	redisClient := redis.NewClient(&redis.Options{Addr: redisAddress, Password: os.Getenv("LMS_TEST_REDIS_PASSWORD")})
	defer redisClient.Close()

	snapshot, err := NewPostgresRepository(pool, redisClient, DefaultEventStream).Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Database.Status != "ready" || snapshot.Redis.Status != "ready" || snapshot.Database.MigrationVersion < 78 || snapshot.Database.SizeBytes < 1 || snapshot.GeneratedAt.IsZero() {
		t.Fatalf("unexpected operational snapshot: %#v", snapshot)
	}
}
