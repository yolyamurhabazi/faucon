package categoryadministration

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCategoryAdministrationLifecyclePreservesImportedLearningData(t *testing.T) {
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

	var imported struct {
		ID, Slug, Locale, Title string
		LegacyID                int64
		Enabled                 bool
		DisplayOrder, Courses   int
		Version                 int64
	}
	err = pool.QueryRow(ctx, `SELECT category.id::text,category.legacy_id,category.slug,category.enabled,category.display_order,translation.locale,translation.title,(SELECT count(*)::int FROM learning.courses course WHERE course.category_id=category.id),category.administration_version FROM learning.categories category JOIN learning.category_translations translation ON translation.category_id=category.id WHERE category.slug='digital-skills' AND translation.locale='en'`).Scan(&imported.ID, &imported.LegacyID, &imported.Slug, &imported.Enabled, &imported.DisplayOrder, &imported.Locale, &imported.Title, &imported.Courses, &imported.Version)
	if err != nil {
		t.Fatal(err)
	}
	if imported.ID != "dfda0efc-d18d-36c5-fe03-5c2b6fe70970" || imported.LegacyID != 1 || imported.Title != "Digital Skills" || imported.Courses != 2 || imported.Version != 1 {
		t.Fatalf("unexpected imported category baseline: %#v", imported)
	}

	actorID, marker := uuid.NewString(), uuid.NewString()[:8]
	categoryIDs := make([]string, 0, 2)
	if _, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,'QA Category Administrator','active',true)`, actorID, "category-admin-"+marker+"@example.test"); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO identity.account_credentials(account_id,auth_version) VALUES($1::uuid,1)`, actorID); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup := context.Background()
		for index := len(categoryIDs) - 1; index >= 0; index-- {
			_, _ = pool.Exec(cleanup, `DELETE FROM learning.categories WHERE id=$1::uuid`, categoryIDs[index])
		}
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.audit_events WHERE actor_public_id=$1::uuid AND resource_type='learning_category'`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.outbox_events WHERE aggregate_type='learning_category' AND aggregate_id=ANY($1::text[])`, categoryIDs)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.idempotency_keys WHERE owner_public_id=$1::uuid`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.accounts WHERE id=$1::uuid`, actorID)
	}()

	repository := NewPostgresRepository(pool)
	rootInput := Input{Slug: "qa-root-" + marker, Enabled: true, DisplayOrder: 0, Locale: "fr", Title: "Catégorie racine " + marker, Subtitle: "Sous-titre privé", Icon: "category-2", CoverImage: "categories/qa-private-cover.webp", SEOTitle: "SEO privé", SEOContent: "Contenu SEO privé"}
	createKey := uuid.NewString()
	root, err := repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: createKey, Input: rootInput})
	if err != nil {
		t.Fatal(err)
	}
	categoryIDs = append(categoryIDs, root.Category.PublicID)
	if root.Category.Version != 1 || root.Category.LegacyID >= 0 || root.Category.Title != rootInput.Title || root.Category.DisplayOrder < 1 || root.Category.UsageCount != 0 {
		t.Fatalf("unexpected root category: %#v", root.Category)
	}
	replay, err := repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: createKey, Input: rootInput})
	if err != nil || !replay.Reused || replay.Category.PublicID != root.Category.PublicID {
		t.Fatalf("expected exact create replay: %#v %v", replay, err)
	}
	if _, err = repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: createKey, Input: Input{Slug: "different-" + marker, Enabled: true, Locale: "fr", Title: "Autre catégorie"}}); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected divergent create rejection, got %v", err)
	}

	childInput := Input{ParentID: root.Category.PublicID, Slug: "qa-child-" + marker, Enabled: true, DisplayOrder: 1, Locale: "fr", Title: "Sous-catégorie " + marker, SecondaryIcon: "book-1"}
	child, err := repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: uuid.NewString(), Input: childInput})
	if err != nil {
		t.Fatal(err)
	}
	categoryIDs = append(categoryIDs, child.Category.PublicID)
	if child.Category.ParentID != root.Category.PublicID || child.Category.ParentTitle != root.Category.Title {
		t.Fatalf("unexpected child hierarchy: %#v", child.Category)
	}
	if _, err = repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: uuid.NewString(), Input: Input{ParentID: child.Category.PublicID, Slug: "qa-grandchild-" + marker, Enabled: true, Locale: "fr", Title: "Niveau interdit"}}); !errors.Is(err, ErrInvalidParent) {
		t.Fatalf("expected third-level hierarchy rejection, got %v", err)
	}
	if _, err = repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: uuid.NewString(), Input: Input{Slug: rootInput.Slug, Enabled: true, Locale: "fr", Title: "Doublon"}}); !errors.Is(err, ErrDuplicateSlug) {
		t.Fatalf("expected duplicate slug rejection, got %v", err)
	}

	page, err := repository.List(ctx, Query{Search: marker, Locale: "fr", Enabled: boolPointer(true), Page: 1, PerPage: 12})
	if err != nil || page.Page.Total != 2 || len(page.Items) != 2 {
		t.Fatalf("unexpected category page: %#v %v", page, err)
	}
	loaded, err := repository.Find(ctx, child.Category.PublicID, "fr")
	if err != nil || loaded.ParentID != root.Category.PublicID || loaded.Title != childInput.Title {
		t.Fatalf("unexpected category detail: %#v %v", loaded, err)
	}
	options, err := repository.ParentOptions(ctx, "fr")
	if err != nil || !containsCategory(options, root.Category.PublicID) || containsCategory(options, child.Category.PublicID) {
		t.Fatalf("unexpected parent options: %#v %v", options, err)
	}

	updatedInput := childInput
	updatedInput.Title = "Sous-catégorie actualisée " + marker
	updatedInput.Slug = "qa-child-updated-" + marker
	updateKey := uuid.NewString()
	updated, err := repository.Update(ctx, UpdateCommand{ActorID: actorID, CategoryID: child.Category.PublicID, IdempotencyKey: updateKey, ExpectedVersion: 1, Input: updatedInput})
	if err != nil || updated.Category.Version != 2 || updated.Category.Title != updatedInput.Title || updated.Category.Slug != updatedInput.Slug {
		t.Fatalf("unexpected category update: %#v %v", updated, err)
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
	if _, err = repository.Delete(ctx, DeleteCommand{ActorID: actorID, CategoryID: imported.ID, IdempotencyKey: uuid.NewString(), ExpectedVersion: imported.Version}); !errors.Is(err, ErrCategoryInUse) {
		t.Fatalf("expected imported course dependency protection, got %v", err)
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
(SELECT count(*)::int FROM platform.audit_events WHERE actor_public_id=$1::uuid AND resource_type='learning_category'),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='learning_category' AND aggregate_id=ANY($2::text[])),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='learning_category' AND aggregate_id=ANY($2::text[]) AND (payload::text ILIKE '%title%' OR payload::text ILIKE '%slug%' OR payload::text ILIKE '%icon%' OR payload::text ILIKE '%image%' OR payload::text ILIKE '%seo%'))`, actorID, categoryIDs).Scan(&audits, &events, &unsafe)
	if err != nil {
		t.Fatal(err)
	}
	if audits != 5 || events != 5 || unsafe != 0 {
		t.Fatalf("unexpected governance counts: %d/%d/%d", audits, events, unsafe)
	}

	var finalID, finalSlug, finalLocale, finalTitle string
	var finalLegacyID, finalVersion int64
	var finalEnabled bool
	var finalOrder, finalCourses int
	err = pool.QueryRow(ctx, `SELECT category.id::text,category.legacy_id,category.slug,category.enabled,category.display_order,translation.locale,translation.title,(SELECT count(*)::int FROM learning.courses course WHERE course.category_id=category.id),category.administration_version FROM learning.categories category JOIN learning.category_translations translation ON translation.category_id=category.id WHERE category.id=$1::uuid AND translation.locale='en'`, imported.ID).Scan(&finalID, &finalLegacyID, &finalSlug, &finalEnabled, &finalOrder, &finalLocale, &finalTitle, &finalCourses, &finalVersion)
	if err != nil || finalID != imported.ID || finalLegacyID != imported.LegacyID || finalSlug != imported.Slug || finalEnabled != imported.Enabled || finalOrder != imported.DisplayOrder || finalLocale != imported.Locale || finalTitle != imported.Title || finalCourses != imported.Courses || finalVersion != imported.Version {
		t.Fatalf("imported category changed: id=%s legacy=%d slug=%s enabled=%t order=%d locale=%s title=%s courses=%d version=%d err=%v", finalID, finalLegacyID, finalSlug, finalEnabled, finalOrder, finalLocale, finalTitle, finalCourses, finalVersion, err)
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
