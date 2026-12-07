package storehighlights

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestStoreHighlightLifecycleKeepsPlacementsIndependent(t *testing.T) {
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
	categoryID, otherCategoryID := uuid.NewString(), uuid.NewString()
	highlightIDs := make([]string, 0, 4)
	if _, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,'QA Store Highlight Administrator','active',true)`, actorID, "store-highlight-admin-"+marker+"@example.test"); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO identity.account_credentials(account_id,auth_version) VALUES($1::uuid,1)`, actorID); err != nil {
		t.Fatal(err)
	}
	for index, id := range []string{categoryID, otherCategoryID} {
		if _, err = pool.Exec(ctx, `INSERT INTO commerce.product_categories(id,slug,enabled,display_order,icon,created_by) VALUES($1::uuid,$2,true,$3,'shopping-bag',$4::uuid)`, id, "qa-highlight-category-"+marker+"-"+uuid.NewString()[:4], index+1, actorID); err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, `INSERT INTO commerce.product_category_translations(category_id,locale,title,subtitle) VALUES($1::uuid,'fr',$2,'Sous-titre QA')`, id, "Rayon QA "+marker+" "+uuid.NewString()[:4]); err != nil {
			t.Fatal(err)
		}
	}
	defer func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.product_category_highlights WHERE category_id=ANY($1::uuid[])`, []string{categoryID, otherCategoryID})
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.product_categories WHERE id=ANY($1::uuid[])`, []string{categoryID, otherCategoryID})
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.audit_events WHERE actor_public_id=$1::uuid`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.outbox_events WHERE aggregate_type='store_category_highlight' AND aggregate_id=ANY($1::text[])`, highlightIDs)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.idempotency_keys WHERE owner_public_id=$1::uuid`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.accounts WHERE id=$1::uuid`, actorID)
	}()

	repository := NewPostgresRepository(pool)
	input := Input{CategoryID: categoryID, Image: "store/highlights/qa-" + marker + ".webp"}
	createKey := uuid.NewString()
	featured, err := repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: createKey, Locale: "fr", Placement: PlacementFeatured, Input: input})
	if err != nil {
		t.Fatal(err)
	}
	highlightIDs = append(highlightIDs, featured.Highlight.PublicID)
	if featured.Highlight.Version != 1 || featured.Highlight.LegacyID >= 0 || featured.Highlight.Placement != PlacementFeatured || featured.Highlight.DisplayOrder < 1 {
		t.Fatalf("unexpected featured highlight: %#v", featured.Highlight)
	}

	replay, err := repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: createKey, Locale: "fr", Placement: PlacementFeatured, Input: input})
	if err != nil || !replay.Reused || replay.Highlight.PublicID != featured.Highlight.PublicID {
		t.Fatalf("expected exact create replay: %#v %v", replay, err)
	}
	if _, err = repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: createKey, Locale: "fr", Placement: PlacementFeatured, Input: Input{CategoryID: otherCategoryID, Image: "store/highlights/other.webp"}}); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected divergent create rejection, got %v", err)
	}
	if _, err = repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: uuid.NewString(), Locale: "fr", Placement: PlacementFeatured, Input: input}); !errors.Is(err, ErrDuplicateCategory) {
		t.Fatalf("expected duplicate category rejection, got %v", err)
	}
	if _, err = repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: uuid.NewString(), Locale: "fr", Placement: PlacementFeatured, Input: Input{CategoryID: uuid.NewString(), Image: "store/highlights/ghost.webp"}}); !errors.Is(err, ErrInvalidCategory) {
		t.Fatalf("expected invalid category rejection, got %v", err)
	}

	// La même catégorie reste légitime sur l'autre emplacement.
	top, err := repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: uuid.NewString(), Locale: "fr", Placement: PlacementTop, Input: input})
	if err != nil {
		t.Fatal(err)
	}
	highlightIDs = append(highlightIDs, top.Highlight.PublicID)
	if top.Highlight.Placement != PlacementTop || top.Highlight.PublicID == featured.Highlight.PublicID {
		t.Fatalf("placements must stay independent: %#v", top.Highlight)
	}

	// Un emplacement ne voit jamais les entrées de l'autre.
	featuredPage, err := repository.List(ctx, Query{Placement: PlacementFeatured, Locale: "fr", Page: 1, PerPage: 12})
	if err != nil {
		t.Fatal(err)
	}
	topPage, err := repository.List(ctx, Query{Placement: PlacementTop, Locale: "fr", Page: 1, PerPage: 12})
	if err != nil {
		t.Fatal(err)
	}
	if containsHighlight(featuredPage.Items, top.Highlight.PublicID) || containsHighlight(topPage.Items, featured.Highlight.PublicID) {
		t.Fatal("a placement leaked into the other")
	}
	if _, err = repository.Find(ctx, PlacementTop, featured.Highlight.PublicID, "fr"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected placement isolation on find, got %v", err)
	}

	options, err := repository.CategoryOptions(ctx, PlacementFeatured, "fr")
	if err != nil {
		t.Fatal(err)
	}
	var highlighted, available bool
	for _, option := range options {
		if option.PublicID == categoryID {
			highlighted = option.Highlighted
		}
		if option.PublicID == otherCategoryID {
			available = !option.Highlighted
		}
	}
	if !highlighted || !available {
		t.Fatalf("category options must flag what is already highlighted: %t %t", highlighted, available)
	}

	updatedInput := Input{CategoryID: otherCategoryID, Image: "store/highlights/qa-updated-" + marker + ".webp", DisplayOrder: 4}
	updateKey := uuid.NewString()
	updated, err := repository.Update(ctx, UpdateCommand{ActorID: actorID, HighlightID: featured.Highlight.PublicID, IdempotencyKey: updateKey, Locale: "fr", Placement: PlacementFeatured, ExpectedVersion: 1, Input: updatedInput})
	if err != nil || updated.Highlight.Version != 2 || updated.Highlight.CategoryID != otherCategoryID || updated.Highlight.DisplayOrder != 4 {
		t.Fatalf("unexpected update: %#v %v", updated, err)
	}
	updateReplay, err := repository.Update(ctx, UpdateCommand{ActorID: actorID, HighlightID: featured.Highlight.PublicID, IdempotencyKey: updateKey, Locale: "fr", Placement: PlacementFeatured, ExpectedVersion: 1, Input: updatedInput})
	if err != nil || !updateReplay.Reused || updateReplay.Highlight.Version != 2 {
		t.Fatalf("expected update replay: %#v %v", updateReplay, err)
	}
	if _, err = repository.Update(ctx, UpdateCommand{ActorID: actorID, HighlightID: featured.Highlight.PublicID, IdempotencyKey: uuid.NewString(), Locale: "fr", Placement: PlacementFeatured, ExpectedVersion: 1, Input: updatedInput}); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("expected stale version rejection, got %v", err)
	}
	if _, err = repository.Update(ctx, UpdateCommand{ActorID: actorID, HighlightID: featured.Highlight.PublicID, IdempotencyKey: uuid.NewString(), Locale: "fr", Placement: PlacementTop, ExpectedVersion: 2, Input: updatedInput}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected placement isolation on update, got %v", err)
	}

	// Une catégorie mise en avant ne peut pas être supprimée de la boutique.
	var restricted bool
	if _, err = pool.Exec(ctx, `DELETE FROM commerce.product_categories WHERE id=$1::uuid`, otherCategoryID); err != nil {
		restricted = true
	}
	if !restricted {
		t.Fatal("a highlighted category must stay undeletable")
	}

	deleteKey := uuid.NewString()
	deleted, err := repository.Delete(ctx, DeleteCommand{ActorID: actorID, HighlightID: featured.Highlight.PublicID, IdempotencyKey: deleteKey, Placement: PlacementFeatured, ExpectedVersion: 2})
	if err != nil || deleted.HighlightID != featured.Highlight.PublicID {
		t.Fatalf("unexpected deletion: %#v %v", deleted, err)
	}
	deleteReplay, err := repository.Delete(ctx, DeleteCommand{ActorID: actorID, HighlightID: featured.Highlight.PublicID, IdempotencyKey: deleteKey, Placement: PlacementFeatured, ExpectedVersion: 2})
	if err != nil || !deleteReplay.Reused {
		t.Fatalf("expected delete replay: %#v %v", deleteReplay, err)
	}
	if _, err = repository.Delete(ctx, DeleteCommand{ActorID: actorID, HighlightID: top.Highlight.PublicID, IdempotencyKey: uuid.NewString(), Placement: PlacementTop, ExpectedVersion: 1}); err != nil {
		t.Fatal(err)
	}

	var audits, events, unsafe int
	err = pool.QueryRow(ctx, `SELECT
(SELECT count(*)::int FROM platform.audit_events WHERE actor_public_id=$1::uuid AND resource_type='store_category_highlight'),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='store_category_highlight' AND aggregate_id=ANY($2::text[])),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='store_category_highlight' AND aggregate_id=ANY($2::text[]) AND (payload::text ILIKE '%image%' OR payload::text ILIKE '%title%' OR payload::text ILIKE '%slug%' OR payload::text ILIKE '%webp%' OR payload::text ILIKE '%qa%'))`, actorID, highlightIDs).Scan(&audits, &events, &unsafe)
	if err != nil {
		t.Fatal(err)
	}
	if audits != 5 || events != 5 || unsafe != 0 {
		t.Fatalf("unexpected governance counts: %d/%d/%d", audits, events, unsafe)
	}
}

func containsHighlight(items []Highlight, publicID string) bool {
	for _, item := range items {
		if item.PublicID == publicID {
			return true
		}
	}
	return false
}
