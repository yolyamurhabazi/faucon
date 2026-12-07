package coursefilters

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	categoryadmin "lms.local/platform/internal/categoryadministration"
)

func TestCourseFilterAdministrationLifecycle(t *testing.T) {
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
	if _, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,'QA Course Filter Administrator','active',true)`, actorID, "filter-admin-"+marker+"@example.test"); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO identity.account_credentials(account_id,auth_version) VALUES($1::uuid,1)`, actorID); err != nil {
		t.Fatal(err)
	}
	categoryRepository := categoryadmin.NewPostgresRepository(pool)
	category, err := categoryRepository.Create(ctx, categoryadmin.CreateCommand{ActorID: actorID, IdempotencyKey: uuid.NewString(), Input: categoryadmin.Input{Slug: "qa-filter-category-" + marker, Enabled: true, Locale: "fr", Title: "Catégorie filtres " + marker}})
	if err != nil {
		t.Fatal(err)
	}
	categoryID := category.Category.PublicID
	filterID := ""
	defer func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM learning.course_filter_course_options WHERE option_id IN (SELECT id FROM learning.course_filter_options WHERE filter_id=$1::uuid)`, filterID)
		_, _ = pool.Exec(cleanup, `DELETE FROM learning.course_filters WHERE id=NULLIF($1,'')::uuid`, filterID)
		_, _ = pool.Exec(cleanup, `DELETE FROM learning.categories WHERE id=$1::uuid`, categoryID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.audit_events WHERE actor_public_id=$1::uuid`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.outbox_events WHERE aggregate_id IN ($1,$2)`, filterID, categoryID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.idempotency_keys WHERE owner_public_id=$1::uuid`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.accounts WHERE id=$1::uuid`, actorID)
	}()

	repository := NewPostgresRepository(pool)
	input := Input{CategoryID: categoryID, Locale: "fr", Title: "Niveau " + marker, Options: []OptionInput{{Title: "Débutant secret"}, {Title: "Expert secret"}}}
	createKey := uuid.NewString()
	created, err := repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: createKey, Input: input})
	if err != nil {
		t.Fatal(err)
	}
	filterID = created.Filter.PublicID
	if created.Filter.Version != 1 || created.Filter.LegacyID >= 0 || len(created.Filter.Options) != 2 || created.Filter.Options[0].LegacyID >= 0 {
		t.Fatalf("unexpected created filter: %#v", created.Filter)
	}
	replay, err := repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: createKey, Input: input})
	if err != nil || !replay.Reused || replay.Filter.PublicID != filterID {
		t.Fatalf("expected create replay: %#v %v", replay, err)
	}
	if _, err = repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: createKey, Input: Input{CategoryID: categoryID, Locale: "fr", Title: "Autre filtre"}}); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected idempotency conflict, got %v", err)
	}
	if _, err = repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: uuid.NewString(), Input: Input{CategoryID: uuid.NewString(), Locale: "fr", Title: "Catégorie absente"}}); !errors.Is(err, ErrInvalidCategory) {
		t.Fatalf("expected invalid category, got %v", err)
	}

	page, err := repository.List(ctx, Query{Search: marker, CategoryID: categoryID, Locale: "fr", Page: 1, PerPage: 12})
	if err != nil || page.Page.Total != 1 || len(page.Items) != 1 || len(page.Items[0].Options) != 2 {
		t.Fatalf("unexpected page: %#v %v", page, err)
	}
	loaded, err := repository.Find(ctx, filterID, "fr")
	if err != nil || loaded.CategoryID != categoryID || loaded.Title != input.Title {
		t.Fatalf("unexpected detail: %#v %v", loaded, err)
	}
	categories, err := repository.CategoryOptions(ctx, "fr")
	if err != nil || !containsCategoryOption(categories, categoryID) {
		t.Fatalf("category option missing: %#v %v", categories, err)
	}
	categoryLoaded, err := categoryRepository.Find(ctx, categoryID, "fr")
	if err != nil || categoryLoaded.UsageCount != 1 {
		t.Fatalf("category filter usage missing: %#v %v", categoryLoaded, err)
	}
	if _, err = categoryRepository.Delete(ctx, categoryadmin.DeleteCommand{ActorID: actorID, CategoryID: categoryID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 1}); !errors.Is(err, categoryadmin.ErrCategoryInUse) {
		t.Fatalf("expected category protection, got %v", err)
	}

	firstID, secondID := created.Filter.Options[0].PublicID, created.Filter.Options[1].PublicID
	updatedInput := Input{CategoryID: categoryID, Locale: "fr", Title: "Niveau actualisé " + marker, Options: []OptionInput{{PublicID: secondID, Title: "Expert actualisé"}, {PublicID: firstID, Title: "Débutant actualisé"}, {Title: "Intermédiaire"}}}
	updateKey := uuid.NewString()
	updated, err := repository.Update(ctx, UpdateCommand{ActorID: actorID, FilterID: filterID, IdempotencyKey: updateKey, ExpectedVersion: 1, Input: updatedInput})
	if err != nil || updated.Filter.Version != 2 || len(updated.Filter.Options) != 3 || updated.Filter.Options[0].PublicID != secondID {
		t.Fatalf("unexpected update: %#v %v", updated, err)
	}
	updateReplay, err := repository.Update(ctx, UpdateCommand{ActorID: actorID, FilterID: filterID, IdempotencyKey: updateKey, ExpectedVersion: 1, Input: updatedInput})
	if err != nil || !updateReplay.Reused || updateReplay.Filter.Version != 2 {
		t.Fatalf("expected update replay: %#v %v", updateReplay, err)
	}
	if _, err = repository.Update(ctx, UpdateCommand{ActorID: actorID, FilterID: filterID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 1, Input: updatedInput}); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("expected stale version rejection, got %v", err)
	}

	var courseID string
	if err = pool.QueryRow(ctx, `SELECT id::text FROM learning.courses ORDER BY id LIMIT 1`).Scan(&courseID); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO learning.course_filter_course_options(course_id,option_id) VALUES($1::uuid,$2::uuid)`, courseID, firstID); err != nil {
		t.Fatal(err)
	}
	removeUsed := Input{CategoryID: categoryID, Locale: "fr", Title: updatedInput.Title, Options: []OptionInput{{PublicID: secondID, Title: "Expert actualisé"}}}
	if _, err = repository.Update(ctx, UpdateCommand{ActorID: actorID, FilterID: filterID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 2, Input: removeUsed}); !errors.Is(err, ErrFilterInUse) {
		t.Fatalf("expected used option protection, got %v", err)
	}
	if _, err = repository.Delete(ctx, DeleteCommand{ActorID: actorID, FilterID: filterID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 2}); !errors.Is(err, ErrFilterInUse) {
		t.Fatalf("expected used filter protection, got %v", err)
	}
	if _, err = pool.Exec(ctx, `DELETE FROM learning.course_filter_course_options WHERE course_id=$1::uuid AND option_id=$2::uuid`, courseID, firstID); err != nil {
		t.Fatal(err)
	}
	finalInput := Input{CategoryID: categoryID, Locale: "fr", Title: "Niveau final " + marker, Options: []OptionInput{{PublicID: secondID, Title: "Expert final"}}}
	finalKey := uuid.NewString()
	finalUpdate, err := repository.Update(ctx, UpdateCommand{ActorID: actorID, FilterID: filterID, IdempotencyKey: finalKey, ExpectedVersion: 2, Input: finalInput})
	if err != nil || finalUpdate.Filter.Version != 3 || len(finalUpdate.Filter.Options) != 1 {
		t.Fatalf("unexpected final update: %#v %v", finalUpdate, err)
	}
	deleteKey := uuid.NewString()
	deleted, err := repository.Delete(ctx, DeleteCommand{ActorID: actorID, FilterID: filterID, IdempotencyKey: deleteKey, ExpectedVersion: 3})
	if err != nil || deleted.FilterID != filterID {
		t.Fatalf("unexpected deletion: %#v %v", deleted, err)
	}
	deleteReplay, err := repository.Delete(ctx, DeleteCommand{ActorID: actorID, FilterID: filterID, IdempotencyKey: deleteKey, ExpectedVersion: 3})
	if err != nil || !deleteReplay.Reused {
		t.Fatalf("expected delete replay: %#v %v", deleteReplay, err)
	}

	var audits, events, unsafe int
	if err = pool.QueryRow(ctx, `SELECT (SELECT count(*)::int FROM platform.audit_events WHERE actor_public_id=$1::uuid AND resource_type='course_filter'),(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='course_filter' AND aggregate_id=$2),(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='course_filter' AND aggregate_id=$2 AND (payload::text ILIKE '%title%' OR payload::text ILIKE '%category%' OR payload::text ILIKE '%secret%'))`, actorID, filterID).Scan(&audits, &events, &unsafe); err != nil {
		t.Fatal(err)
	}
	if audits != 4 || events != 4 || unsafe != 0 {
		t.Fatalf("unexpected governance counts: %d/%d/%d", audits, events, unsafe)
	}
	if _, err = categoryRepository.Delete(ctx, categoryadmin.DeleteCommand{ActorID: actorID, CategoryID: categoryID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 1}); err != nil {
		t.Fatalf("category should be removable after filter deletion: %v", err)
	}
}

func containsCategoryOption(items []CategoryOption, id string) bool {
	for _, item := range items {
		if item.PublicID == id {
			return true
		}
	}
	return false
}
