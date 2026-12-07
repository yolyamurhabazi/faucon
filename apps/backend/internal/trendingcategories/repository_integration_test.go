package trendingcategories

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestTrendingCategoryAdministrationLifecycle(t *testing.T) {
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
	actorID, marker := uuid.NewString(), uuid.NewString()[:8]
	if _, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,'QA Trending Administrator','active',true)`, actorID, "trend-admin-"+marker+"@example.test"); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO identity.account_credentials(account_id,auth_version) VALUES($1::uuid,1)`, actorID); err != nil {
		t.Fatal(err)
	}
	var categoryID string
	if err = pool.QueryRow(ctx, `SELECT id::text FROM learning.categories ORDER BY id LIMIT 1`).Scan(&categoryID); err != nil {
		t.Fatal(err)
	}
	trendID := ""
	defer func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM content.trending_categories WHERE id=NULLIF($1,'')::uuid`, trendID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.audit_events WHERE actor_public_id=$1::uuid`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.outbox_events WHERE aggregate_type='trending_category' AND aggregate_id=$1`, trendID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.idempotency_keys WHERE owner_public_id=$1::uuid`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.accounts WHERE id=$1::uuid`, actorID)
	}()
	repository := NewPostgresRepository(pool)
	createKey := uuid.NewString()
	input := Input{CategoryID: categoryID, Icon: "category-2", Color: "#2563EB"}
	created, err := repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: createKey, Locale: "fr", Input: input})
	if err != nil {
		t.Fatal(err)
	}
	trendID = created.Trend.PublicID
	if created.Trend.LegacyID >= 0 || created.Trend.Version != 1 || created.Trend.CategoryID != categoryID {
		t.Fatalf("unexpected trend: %#v", created.Trend)
	}
	replay, err := repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: createKey, Locale: "fr", Input: input})
	if err != nil || !replay.Reused || replay.Trend.PublicID != trendID {
		t.Fatalf("expected create replay: %#v %v", replay, err)
	}
	if _, err = repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: createKey, Locale: "fr", Input: Input{CategoryID: categoryID, Icon: "book-1", Color: "#111827"}}); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected idempotency conflict: %v", err)
	}
	page, err := repository.List(ctx, Query{Search: created.Trend.CategorySlug, Locale: "fr", Page: 1, PerPage: 12})
	if err != nil || page.Page.Total < 1 || len(page.Items) < 1 {
		t.Fatalf("unexpected page: %#v %v", page, err)
	}
	loaded, err := repository.Find(ctx, trendID, "fr")
	if err != nil || loaded.Icon != "category-2" {
		t.Fatalf("unexpected detail: %#v %v", loaded, err)
	}
	options, err := repository.CategoryOptions(ctx, "fr")
	if err != nil || len(options) < 1 {
		t.Fatalf("unexpected options: %#v %v", options, err)
	}
	updateKey := uuid.NewString()
	updated, err := repository.Update(ctx, UpdateCommand{ActorID: actorID, TrendID: trendID, IdempotencyKey: updateKey, Locale: "fr", ExpectedVersion: 1, Input: Input{CategoryID: categoryID, Icon: "book-1", Color: "#111827"}})
	if err != nil || updated.Trend.Version != 2 || updated.Trend.Icon != "book-1" {
		t.Fatalf("unexpected update: %#v %v", updated, err)
	}
	if _, err = repository.Update(ctx, UpdateCommand{ActorID: actorID, TrendID: trendID, IdempotencyKey: uuid.NewString(), Locale: "fr", ExpectedVersion: 1, Input: input}); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("expected stale conflict: %v", err)
	}
	deleted, err := repository.Delete(ctx, DeleteCommand{ActorID: actorID, TrendID: trendID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 2})
	if err != nil || deleted.TrendID != trendID {
		t.Fatalf("unexpected delete: %#v %v", deleted, err)
	}
	if _, err = repository.Find(ctx, trendID, "fr"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected missing trend: %v", err)
	}
	var audits, outbox, leaks int
	if err = pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM platform.audit_events WHERE actor_public_id=$1::uuid AND resource_type='trending_category'),(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='trending_category' AND aggregate_id=$2),(SELECT count(*) FROM platform.outbox_events WHERE aggregate_type='trending_category' AND aggregate_id=$2 AND (payload::text ILIKE '%icon%' OR payload::text ILIKE '%color%' OR payload::text ILIKE '%title%'))`, actorID, trendID).Scan(&audits, &outbox, &leaks); err != nil {
		t.Fatal(err)
	}
	if audits != 3 || outbox != 3 || leaks != 0 {
		t.Fatalf("unexpected governance %d/%d/%d", audits, outbox, leaks)
	}
	for _, value := range options {
		if strings.TrimSpace(value.Title) == "" {
			t.Fatalf("empty category title: %#v", value)
		}
	}
}
