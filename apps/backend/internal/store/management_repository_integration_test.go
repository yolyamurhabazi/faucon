package store

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestProductEditorialWorkflowIsIdempotentAndModerated(t *testing.T) {
	databaseURL := os.Getenv("LMS_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("LMS_TEST_POSTGRES_URL is not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var ownerID, moderatorID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM identity.accounts WHERE status='active' ORDER BY legacy_id NULLS LAST,id LIMIT 1`).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT id::text FROM identity.accounts WHERE status='active' ORDER BY legacy_id NULLS LAST,id OFFSET 1 LIMIT 1`).Scan(&moderatorID); err != nil {
		moderatorID = ownerID
	}
	repository := NewPostgresRepository(pool)
	suffix := uuid.NewString()
	input := ProductInput{
		Locale:             "fr",
		Title:              "Guide QA " + suffix,
		Slug:               "guide-qa-" + suffix,
		Summary:            "Preuve du workflow éditorial.",
		Description:        "Un produit reste privé jusqu'à une décision explicite de modération.",
		Type:               "physical",
		Currency:           "USD",
		PriceMinor:         2500,
		UnlimitedInventory: true,
		OrderingEnabled:    true,
		Thumbnail:          "/assets/admin/img/products/product-1.jpg",
	}
	createKey := uuid.NewString()
	created, err := repository.CreateOwned(ctx, ownerID, createKey, input)
	if err != nil {
		t.Fatal(err)
	}
	productID := created.Product.PublicID
	t.Cleanup(func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.audit_events WHERE resource_type='store_product' AND resource_public_id=$1`, productID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.outbox_events WHERE aggregate_type='store_product' AND aggregate_id=$1`, productID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.idempotency_keys WHERE scope LIKE 'store.product.%' AND owner_public_id IN ($1::uuid,$2::uuid)`, ownerID, moderatorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.products WHERE id=$1::uuid`, productID)
	})
	if created.Product.Status != "draft" || created.Product.Title != input.Title || created.Product.Thumbnail == "" {
		t.Fatalf("created=%#v", created)
	}
	replayed, err := repository.CreateOwned(ctx, ownerID, createKey, input)
	if err != nil || !replayed.Reused || replayed.Product.PublicID != productID {
		t.Fatalf("replay=%#v err=%v", replayed, err)
	}
	if _, err := repository.FindPublic(ctx, input.Slug, "fr"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("draft product became public: %v", err)
	}
	owned, err := repository.ListOwned(ctx, ManagementQuery{OwnerID: ownerID, Search: suffix, Locale: "fr", Page: 1, PerPage: 12})
	if err != nil || owned.Page.Total != 1 || len(owned.Items) != 1 {
		t.Fatalf("owned=%#v err=%v", owned, err)
	}
	submitted, err := repository.SubmitOwned(ctx, ownerID, productID, uuid.NewString())
	if err != nil || submitted.Product.Status != "pending" || submitted.Product.SubmittedAt == "" {
		t.Fatalf("submitted=%#v err=%v", submitted, err)
	}
	if _, err := repository.UpdateOwned(ctx, ownerID, productID, uuid.NewString(), input); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.Moderate(ctx, moderatorID, productID, uuid.NewString(), ModerationInput{Decision: "approve"}); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("draft moderation err=%v", err)
	}
	if _, err := repository.SubmitOwned(ctx, ownerID, productID, uuid.NewString()); err != nil {
		t.Fatal(err)
	}
	moderationKey := uuid.NewString()
	published, err := repository.Moderate(ctx, moderatorID, productID, moderationKey, ModerationInput{Decision: "approve", Note: "Métadonnées vérifiées."})
	if err != nil || published.Product.Status != "active" || published.Product.PublishedAt == "" {
		t.Fatalf("published=%#v err=%v", published, err)
	}
	moderationReplay, err := repository.Moderate(ctx, moderatorID, productID, moderationKey, ModerationInput{Decision: "approve", Note: "Métadonnées vérifiées."})
	if err != nil || !moderationReplay.Reused || moderationReplay.Product.PublicID != productID {
		t.Fatalf("moderation replay=%#v err=%v", moderationReplay, err)
	}
	if _, err := repository.Moderate(ctx, moderatorID, productID, moderationKey, ModerationInput{Decision: "reject", Note: "Décision divergente."}); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("divergent replay err=%v", err)
	}
	public, err := repository.FindPublic(ctx, input.Slug, "fr")
	if err != nil || public.PublicID != productID {
		t.Fatalf("public=%#v err=%v", public, err)
	}
	var audits, events int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*)::int FROM platform.audit_events WHERE resource_type='store_product' AND resource_public_id=$1),(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='store_product' AND aggregate_id=$1)`, productID).Scan(&audits, &events); err != nil {
		t.Fatal(err)
	}
	if audits != 5 || events != 5 {
		t.Fatalf("audits=%d events=%d", audits, events)
	}
}
