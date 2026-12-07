package storecategories

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestStoreCategoryAdministrationLifecyclePreservesImportedCatalog(t *testing.T) {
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

	// The imported baseline is asserted only where the snapshot actually carries it:
	// lms_v3 holds two imported store categories, the sanitized database holds none.
	type baseline struct {
		ID, Slug string
		LegacyID int64
		Version  int64
		Products int
		Enabled  bool
		Order    int
	}
	var imported *baseline
	var candidate baseline
	err = pool.QueryRow(ctx, `SELECT category.id::text,category.legacy_id,category.slug,category.enabled,category.display_order,(SELECT count(*)::int FROM commerce.products value WHERE value.category_id=category.id),category.administration_version FROM commerce.product_categories category WHERE category.legacy_id>0 ORDER BY category.legacy_id LIMIT 1`).Scan(&candidate.ID, &candidate.LegacyID, &candidate.Slug, &candidate.Enabled, &candidate.Order, &candidate.Products, &candidate.Version)
	switch {
	case err == nil:
		imported = &candidate
	case errors.Is(err, pgx.ErrNoRows):
		imported = nil
	default:
		t.Fatal(err)
	}

	actorID, marker := uuid.NewString(), uuid.NewString()[:8]
	categoryIDs := make([]string, 0, 3)
	productID := uuid.NewString()
	if _, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,'QA Store Category Administrator','active',true)`, actorID, "store-category-admin-"+marker+"@example.test"); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO identity.account_credentials(account_id,auth_version) VALUES($1::uuid,1)`, actorID); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.products WHERE id=$1::uuid`, productID)
		for index := len(categoryIDs) - 1; index >= 0; index-- {
			_, _ = pool.Exec(cleanup, `DELETE FROM commerce.product_categories WHERE id=$1::uuid`, categoryIDs[index])
		}
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.audit_events WHERE actor_public_id=$1::uuid AND resource_type='store_category'`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.outbox_events WHERE aggregate_type='store_category' AND aggregate_id=ANY($1::text[])`, categoryIDs)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.idempotency_keys WHERE owner_public_id=$1::uuid`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.accounts WHERE id=$1::uuid`, actorID)
	}()

	repository := NewPostgresRepository(pool)
	rootInput := Input{Slug: "qa-store-root-" + marker, Enabled: true, Locale: "fr", Title: "Rayon racine " + marker, Subtitle: "Sous-titre privé du rayon", Icon: "shop", SEOTitle: "SEO privé", SEODescription: "Description SEO privée"}
	createKey := uuid.NewString()
	root, err := repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: createKey, Input: rootInput})
	if err != nil {
		t.Fatal(err)
	}
	categoryIDs = append(categoryIDs, root.Category.PublicID)
	if root.Category.Version != 1 || root.Category.LegacyID >= 0 || root.Category.Title != rootInput.Title || root.Category.DisplayOrder < 1 || root.Category.ProductCount != 0 || root.Category.ChildCount != 0 {
		t.Fatalf("unexpected root store category: %#v", root.Category)
	}

	replay, err := repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: createKey, Input: rootInput})
	if err != nil || !replay.Reused || replay.Category.PublicID != root.Category.PublicID {
		t.Fatalf("expected exact create replay: %#v %v", replay, err)
	}
	if _, err = repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: createKey, Input: Input{Slug: "qa-store-other-" + marker, Enabled: true, Locale: "fr", Title: "Autre rayon", Subtitle: "Autre sous-titre", Icon: "shop"}}); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected divergent create rejection, got %v", err)
	}

	childInput := Input{ParentID: root.Category.PublicID, Slug: "qa-store-child-" + marker, Enabled: true, DisplayOrder: 1, Locale: "fr", Title: "Sous-rayon " + marker, Subtitle: "Sous-titre du sous-rayon", Icon: "book-1"}
	child, err := repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: uuid.NewString(), Input: childInput})
	if err != nil {
		t.Fatal(err)
	}
	categoryIDs = append(categoryIDs, child.Category.PublicID)
	if child.Category.ParentID != root.Category.PublicID || child.Category.ParentTitle != root.Category.Title {
		t.Fatalf("unexpected child hierarchy: %#v", child.Category)
	}
	if _, err = repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: uuid.NewString(), Input: Input{ParentID: child.Category.PublicID, Slug: "qa-store-grandchild-" + marker, Enabled: true, Locale: "fr", Title: "Niveau interdit", Subtitle: "Trois niveaux", Icon: "shop"}}); !errors.Is(err, ErrInvalidParent) {
		t.Fatalf("expected third-level hierarchy rejection, got %v", err)
	}
	if _, err = repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: uuid.NewString(), Input: Input{Slug: rootInput.Slug, Enabled: true, Locale: "fr", Title: "Doublon de slug", Subtitle: "Doublon", Icon: "shop"}}); !errors.Is(err, ErrDuplicateSlug) {
		t.Fatalf("expected duplicate slug rejection, got %v", err)
	}

	page, err := repository.List(ctx, Query{Search: marker, Locale: "fr", Enabled: boolPointer(true), Page: 1, PerPage: 12})
	if err != nil || page.Page.Total != 2 || len(page.Items) != 2 {
		t.Fatalf("unexpected store category page: %#v %v", page, err)
	}
	loaded, err := repository.Find(ctx, child.Category.PublicID, "fr")
	if err != nil || loaded.ParentID != root.Category.PublicID || loaded.Title != childInput.Title || loaded.Subtitle != childInput.Subtitle {
		t.Fatalf("unexpected store category detail: %#v %v", loaded, err)
	}
	options, err := repository.ParentOptions(ctx, "fr")
	if err != nil || !containsCategory(options, root.Category.PublicID) || containsCategory(options, child.Category.PublicID) {
		t.Fatalf("unexpected parent options: %#v %v", options, err)
	}

	updatedInput := childInput
	updatedInput.Title = "Sous-rayon actualisé " + marker
	updatedInput.Slug = "qa-store-child-updated-" + marker
	updateKey := uuid.NewString()
	updated, err := repository.Update(ctx, UpdateCommand{ActorID: actorID, CategoryID: child.Category.PublicID, IdempotencyKey: updateKey, ExpectedVersion: 1, Input: updatedInput})
	if err != nil || updated.Category.Version != 2 || updated.Category.Title != updatedInput.Title || updated.Category.Slug != updatedInput.Slug {
		t.Fatalf("unexpected store category update: %#v %v", updated, err)
	}
	updateReplay, err := repository.Update(ctx, UpdateCommand{ActorID: actorID, CategoryID: child.Category.PublicID, IdempotencyKey: updateKey, ExpectedVersion: 1, Input: updatedInput})
	if err != nil || !updateReplay.Reused || updateReplay.Category.Version != 2 {
		t.Fatalf("expected update replay: %#v %v", updateReplay, err)
	}
	if _, err = repository.Update(ctx, UpdateCommand{ActorID: actorID, CategoryID: child.Category.PublicID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 1, Input: updatedInput}); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("expected stale version rejection, got %v", err)
	}
	if _, err = repository.Delete(ctx, DeleteCommand{ActorID: actorID, CategoryID: root.Category.PublicID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 1}); !errors.Is(err, ErrCategoryInUse) {
		t.Fatalf("expected child dependency protection, got %v", err)
	}

	// A category that still carries a product cannot be removed, whatever Laravel used to do.
	if _, err = pool.Exec(ctx, `INSERT INTO commerce.products(id,creator_account_id,category_id,slug,product_type,status,currency,unlimited_inventory,created_at,updated_at) VALUES($1::uuid,$2::uuid,$3::uuid,$4,'virtual','draft','EUR',true,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, productID, actorID, child.Category.PublicID, "qa-store-product-"+marker); err != nil {
		t.Fatal(err)
	}
	if _, err = repository.Delete(ctx, DeleteCommand{ActorID: actorID, CategoryID: child.Category.PublicID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 2}); !errors.Is(err, ErrCategoryInUse) {
		t.Fatalf("expected product dependency protection, got %v", err)
	}
	withProduct, err := repository.Find(ctx, child.Category.PublicID, "fr")
	if err != nil || withProduct.ProductCount != 1 {
		t.Fatalf("unexpected product count: %#v %v", withProduct, err)
	}
	if _, err = pool.Exec(ctx, `DELETE FROM commerce.products WHERE id=$1::uuid`, productID); err != nil {
		t.Fatal(err)
	}

	deleteKey := uuid.NewString()
	deleted, err := repository.Delete(ctx, DeleteCommand{ActorID: actorID, CategoryID: child.Category.PublicID, IdempotencyKey: deleteKey, ExpectedVersion: 2})
	if err != nil || deleted.CategoryID != child.Category.PublicID {
		t.Fatalf("unexpected child deletion: %#v %v", deleted, err)
	}
	deleteReplay, err := repository.Delete(ctx, DeleteCommand{ActorID: actorID, CategoryID: child.Category.PublicID, IdempotencyKey: deleteKey, ExpectedVersion: 2})
	if err != nil || !deleteReplay.Reused || deleteReplay.CategoryID != child.Category.PublicID {
		t.Fatalf("expected delete replay: %#v %v", deleteReplay, err)
	}
	rootDelete, err := repository.Delete(ctx, DeleteCommand{ActorID: actorID, CategoryID: root.Category.PublicID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 1})
	if err != nil || rootDelete.CategoryID != root.Category.PublicID {
		t.Fatalf("unexpected root deletion: %#v %v", rootDelete, err)
	}

	var audits, events, unsafe int
	err = pool.QueryRow(ctx, `SELECT
(SELECT count(*)::int FROM platform.audit_events WHERE actor_public_id=$1::uuid AND resource_type='store_category'),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='store_category' AND aggregate_id=ANY($2::text[])),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='store_category' AND aggregate_id=ANY($2::text[]) AND (payload::text ILIKE '%title%' OR payload::text ILIKE '%slug%' OR payload::text ILIKE '%icon%' OR payload::text ILIKE '%seo%' OR payload::text ILIKE '%qa%'))`, actorID, categoryIDs).Scan(&audits, &events, &unsafe)
	if err != nil {
		t.Fatal(err)
	}
	if audits != 5 || events != 5 || unsafe != 0 {
		t.Fatalf("unexpected governance counts: %d/%d/%d", audits, events, unsafe)
	}

	if imported == nil {
		return
	}
	if imported.Products > 0 {
		if _, err = repository.Delete(ctx, DeleteCommand{ActorID: actorID, CategoryID: imported.ID, IdempotencyKey: uuid.NewString(), ExpectedVersion: imported.Version}); !errors.Is(err, ErrCategoryInUse) {
			t.Fatalf("expected imported product dependency protection, got %v", err)
		}
	}
	var final baseline
	err = pool.QueryRow(ctx, `SELECT category.id::text,category.legacy_id,category.slug,category.enabled,category.display_order,(SELECT count(*)::int FROM commerce.products value WHERE value.category_id=category.id),category.administration_version FROM commerce.product_categories category WHERE category.id=$1::uuid`, imported.ID).Scan(&final.ID, &final.LegacyID, &final.Slug, &final.Enabled, &final.Order, &final.Products, &final.Version)
	if err != nil || final != *imported {
		t.Fatalf("imported store category changed: %#v -> %#v err=%v", *imported, final, err)
	}
}

func boolPointer(value bool) *bool { return &value }

func containsCategory(items []Category, publicID string) bool {
	for _, item := range items {
		if item.PublicID == publicID {
			return true
		}
	}
	return false
}
