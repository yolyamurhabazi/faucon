package storereviews

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestStoreReviewModerationKeepsProductAggregatesHonest(t *testing.T) {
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

	actorID, authorID, marker := uuid.NewString(), uuid.NewString(), uuid.NewString()[:8]
	categoryID, productID := uuid.NewString(), uuid.NewString()
	reviewID := uuid.NewString()

	for id, name := range map[string]string{actorID: "QA Store Review Administrator", authorID: "QA Store Review Author"} {
		if _, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,$3,'active',true)`, id, "store-review-"+id[:8]+"-"+marker+"@example.test", name); err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, `INSERT INTO identity.account_credentials(account_id,auth_version) VALUES($1::uuid,1)`, id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = pool.Exec(ctx, `INSERT INTO commerce.product_categories(id,slug,enabled,display_order,icon,created_by) VALUES($1::uuid,$2,true,1,'shopping-bag',$3::uuid)`, categoryID, "qa-review-category-"+marker, actorID); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO commerce.product_category_translations(category_id,locale,title,subtitle) VALUES($1::uuid,'fr',$2,'Sous-titre QA')`, categoryID, "Rayon avis QA "+marker); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO commerce.products(id,creator_account_id,category_id,slug,product_type,status,currency,unlimited_inventory,published_at,created_at,updated_at) VALUES($1::uuid,$2::uuid,$3::uuid,$4,'virtual','active','EUR',true,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, productID, actorID, categoryID, "qa-review-product-"+marker); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.product_reviews WHERE product_id=$1::uuid`, productID)
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.products WHERE id=$1::uuid`, productID)
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.product_categories WHERE id=$1::uuid`, categoryID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.audit_events WHERE actor_public_id=$1::uuid`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.outbox_events WHERE aggregate_type='store_review' AND aggregate_id=$1`, reviewID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.idempotency_keys WHERE owner_public_id=$1::uuid`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, []string{actorID, authorID})
	}()

	aggregates := func() (float64, int) {
		var rating float64
		var count int
		if err := pool.QueryRow(ctx, `SELECT rating,review_count FROM commerce.products WHERE id=$1::uuid`, productID).Scan(&rating, &count); err != nil {
			t.Fatal(err)
		}
		return rating, count
	}

	if rating, count := aggregates(); rating != 0 || count != 0 {
		t.Fatalf("a product without review must start at zero: %v/%d", rating, count)
	}

	// L'avis arrive en attente : il ne doit pas encore compter dans la vitrine.
	if _, err = pool.Exec(ctx, `INSERT INTO commerce.product_reviews(id,product_id,author_account_id,product_quality,purchase_worth,delivery_quality,seller_quality,rating,body,status) VALUES($1::uuid,$2::uuid,$3::uuid,5,4,5,4,4.50,$4,'pending')`, reviewID, productID, authorID, "Très bon produit "+marker); err != nil {
		t.Fatal(err)
	}
	if rating, count := aggregates(); rating != 0 || count != 0 {
		t.Fatalf("a pending review must not count: %v/%d", rating, count)
	}

	repository := NewPostgresRepository(pool)
	loaded, err := repository.Find(ctx, reviewID)
	if err != nil || loaded.Status != StatusPending || loaded.Version != 1 || loaded.Rating != 4.5 || loaded.AuthorName != "QA Store Review Author" {
		t.Fatalf("unexpected review: %#v %v", loaded, err)
	}
	if loaded.ProductQuality != 5 || loaded.PurchaseWorth != 4 || loaded.DeliveryQuality != 5 || loaded.SellerQuality != 4 {
		t.Fatalf("detail ratings were lost: %#v", loaded)
	}

	// Publication : les agrégats du produit suivent.
	publishKey := uuid.NewString()
	published, err := repository.Moderate(ctx, ModerateCommand{ActorID: actorID, ReviewID: reviewID, IdempotencyKey: publishKey, ExpectedVersion: 1, Status: StatusActive})
	if err != nil || published.Review.Status != StatusActive || published.Review.Version != 2 || published.Review.ModeratorName != "QA Store Review Administrator" || published.Review.ModeratedAt == nil {
		t.Fatalf("unexpected publication: %#v %v", published, err)
	}
	if rating, count := aggregates(); rating != 4.5 || count != 1 {
		t.Fatalf("publishing must refresh the aggregates: %v/%d", rating, count)
	}
	replay, err := repository.Moderate(ctx, ModerateCommand{ActorID: actorID, ReviewID: reviewID, IdempotencyKey: publishKey, ExpectedVersion: 1, Status: StatusActive})
	if err != nil || !replay.Reused || replay.Review.Version != 2 {
		t.Fatalf("expected moderation replay: %#v %v", replay, err)
	}
	if _, err = repository.Moderate(ctx, ModerateCommand{ActorID: actorID, ReviewID: reviewID, IdempotencyKey: publishKey, ExpectedVersion: 1, Status: StatusPending}); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected divergent replay rejection, got %v", err)
	}
	if _, err = repository.Moderate(ctx, ModerateCommand{ActorID: actorID, ReviewID: reviewID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 1, Status: StatusPending}); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("expected stale version rejection, got %v", err)
	}
	if _, err = repository.Moderate(ctx, ModerateCommand{ActorID: actorID, ReviewID: reviewID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 2, Status: "deleted"}); !errors.Is(err, ErrInvalidStatus) {
		t.Fatalf("expected invalid status rejection, got %v", err)
	}

	// La synthèse porte sur tous les avis, pas sur la page.
	page, err := repository.List(ctx, Query{Search: marker, Status: StatusActive, ProductID: productID, Page: 1, PerPage: 12})
	if err != nil || page.Page.Total != 1 || len(page.Items) != 1 {
		t.Fatalf("unexpected review page: %#v %v", page, err)
	}
	if page.Summary.Published < 1 || page.Summary.AverageRating <= 0 {
		t.Fatalf("unexpected summary: %#v", page.Summary)
	}
	pending, err := repository.List(ctx, Query{Search: marker, Status: StatusPending, Page: 1, PerPage: 12})
	if err != nil || pending.Page.Total != 0 {
		t.Fatalf("status filter is wrong: %#v %v", pending, err)
	}
	outOfRange, err := repository.List(ctx, Query{Search: marker, To: "2000-01-01", Page: 1, PerPage: 12})
	if err != nil || outOfRange.Page.Total != 0 {
		t.Fatalf("date filter is wrong: %#v %v", outOfRange, err)
	}

	// Retrait : les agrégats redescendent.
	hidden, err := repository.Moderate(ctx, ModerateCommand{ActorID: actorID, ReviewID: reviewID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 2, Status: StatusPending})
	if err != nil || hidden.Review.Status != StatusPending || hidden.Review.Version != 3 {
		t.Fatalf("unexpected withdrawal: %#v %v", hidden, err)
	}
	if rating, count := aggregates(); rating != 0 || count != 0 {
		t.Fatalf("withdrawing must refresh the aggregates: %v/%d", rating, count)
	}

	deleteKey := uuid.NewString()
	deleted, err := repository.Delete(ctx, DeleteCommand{ActorID: actorID, ReviewID: reviewID, IdempotencyKey: deleteKey, ExpectedVersion: 3})
	if err != nil || deleted.ReviewID != reviewID || deleted.ProductID != productID {
		t.Fatalf("unexpected deletion: %#v %v", deleted, err)
	}
	deleteReplay, err := repository.Delete(ctx, DeleteCommand{ActorID: actorID, ReviewID: reviewID, IdempotencyKey: deleteKey, ExpectedVersion: 3})
	if err != nil || !deleteReplay.Reused {
		t.Fatalf("expected delete replay: %#v %v", deleteReplay, err)
	}
	if _, err = repository.Find(ctx, reviewID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected the review to be gone, got %v", err)
	}
	if rating, count := aggregates(); rating != 0 || count != 0 {
		t.Fatalf("deleting must leave the aggregates at zero: %v/%d", rating, count)
	}

	var audits, events, unsafe int
	err = pool.QueryRow(ctx, `SELECT
(SELECT count(*)::int FROM platform.audit_events WHERE actor_public_id=$1::uuid AND resource_type='store_review'),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='store_review' AND aggregate_id=$2),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='store_review' AND aggregate_id=$2 AND (payload::text ILIKE '%bon produit%' OR payload::text ILIKE '%author%' OR payload::text ILIKE '%qa%'))`, actorID, reviewID).Scan(&audits, &events, &unsafe)
	if err != nil {
		t.Fatal(err)
	}
	if audits != 3 || events != 3 || unsafe != 0 {
		t.Fatalf("unexpected governance counts: %d/%d/%d", audits, events, unsafe)
	}
}
