package storefilters

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestStoreFilterLifecycleProtectsOptionsChosenByProducts(t *testing.T) {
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
	categoryID, productID := uuid.NewString(), uuid.NewString()
	filterIDs := make([]string, 0, 2)
	if _, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,'QA Store Filter Administrator','active',true)`, actorID, "store-filter-admin-"+marker+"@example.test"); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO identity.account_credentials(account_id,auth_version) VALUES($1::uuid,1)`, actorID); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO commerce.product_categories(id,slug,enabled,display_order,icon,created_by) VALUES($1::uuid,$2,true,1,'shopping-bag',$3::uuid)`, categoryID, "qa-filter-category-"+marker, actorID); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO commerce.product_category_translations(category_id,locale,title,subtitle) VALUES($1::uuid,'fr',$2,'Sous-titre QA')`, categoryID, "Rayon filtres QA "+marker); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO commerce.products(id,creator_account_id,category_id,slug,product_type,status,currency,unlimited_inventory,created_at,updated_at) VALUES($1::uuid,$2::uuid,$3::uuid,$4,'virtual','draft','EUR',true,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, productID, actorID, categoryID, "qa-filter-product-"+marker); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.product_selected_filter_options WHERE product_id=$1::uuid`, productID)
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.products WHERE id=$1::uuid`, productID)
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.product_filters WHERE category_id=$1::uuid`, categoryID)
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.product_categories WHERE id=$1::uuid`, categoryID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.audit_events WHERE actor_public_id=$1::uuid`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.outbox_events WHERE aggregate_type='store_filter' AND aggregate_id=ANY($1::text[])`, filterIDs)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.idempotency_keys WHERE owner_public_id=$1::uuid`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.accounts WHERE id=$1::uuid`, actorID)
	}()

	repository := NewPostgresRepository(pool)
	input := Input{
		CategoryID: categoryID,
		Locale:     "fr",
		Title:      "Matière " + marker,
		Options:    []OptionInput{{Title: "Coton"}, {Title: "Lin"}, {Title: "Laine"}},
	}
	createKey := uuid.NewString()
	created, err := repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: createKey, Input: input})
	if err != nil {
		t.Fatal(err)
	}
	filterIDs = append(filterIDs, created.Filter.PublicID)
	if created.Filter.Version != 1 || created.Filter.LegacyID >= 0 || created.Filter.OptionCount != 3 || len(created.Filter.Options) != 3 {
		t.Fatalf("unexpected filter: %#v", created.Filter)
	}
	for index, option := range created.Filter.Options {
		if option.DisplayOrder != index+1 || option.Title != input.Options[index].Title || option.UsageCount != 0 {
			t.Fatalf("unexpected option %d: %#v", index, option)
		}
	}

	replay, err := repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: createKey, Input: input})
	if err != nil || !replay.Reused || replay.Filter.PublicID != created.Filter.PublicID {
		t.Fatalf("expected exact create replay: %#v %v", replay, err)
	}
	if _, err = repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: createKey, Input: Input{CategoryID: categoryID, Locale: "fr", Title: "Autre " + marker, Options: []OptionInput{{Title: "X"}}}}); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected divergent create rejection, got %v", err)
	}
	if _, err = repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: uuid.NewString(), Input: Input{CategoryID: uuid.NewString(), Locale: "fr", Title: "Fantôme " + marker, Options: []OptionInput{{Title: "X"}}}}); !errors.Is(err, ErrInvalidCategory) {
		t.Fatalf("expected invalid category rejection, got %v", err)
	}

	// Un produit choisit la deuxième option : elle devient indestructible.
	chosen := created.Filter.Options[1].PublicID
	if _, err = pool.Exec(ctx, `INSERT INTO commerce.product_selected_filter_options(product_id,option_id) VALUES($1::uuid,$2::uuid)`, productID, chosen); err != nil {
		t.Fatal(err)
	}

	// Réordonner et renommer les options conservées reste permis.
	reordered := Input{
		CategoryID: categoryID,
		Locale:     "fr",
		Title:      "Matière actualisée " + marker,
		Options: []OptionInput{
			{PublicID: created.Filter.Options[1].PublicID, Title: "Lin lavé"},
			{PublicID: created.Filter.Options[0].PublicID, Title: "Coton bio"},
			{PublicID: created.Filter.Options[2].PublicID, Title: "Laine"},
		},
	}
	updateKey := uuid.NewString()
	updated, err := repository.Update(ctx, UpdateCommand{ActorID: actorID, FilterID: created.Filter.PublicID, IdempotencyKey: updateKey, ExpectedVersion: 1, Input: reordered})
	if err != nil || updated.Filter.Version != 2 || len(updated.Filter.Options) != 3 {
		t.Fatalf("unexpected update: %#v %v", updated, err)
	}
	if updated.Filter.Options[0].PublicID != chosen || updated.Filter.Options[0].Title != "Lin lavé" || updated.Filter.Options[0].UsageCount != 1 {
		t.Fatalf("reordering lost the chosen option: %#v", updated.Filter.Options)
	}
	if updated.Filter.UsageCount != 1 {
		t.Fatalf("unexpected filter usage: %d", updated.Filter.UsageCount)
	}
	updateReplay, err := repository.Update(ctx, UpdateCommand{ActorID: actorID, FilterID: created.Filter.PublicID, IdempotencyKey: updateKey, ExpectedVersion: 1, Input: reordered})
	if err != nil || !updateReplay.Reused || updateReplay.Filter.Version != 2 {
		t.Fatalf("expected update replay: %#v %v", updateReplay, err)
	}
	if _, err = repository.Update(ctx, UpdateCommand{ActorID: actorID, FilterID: created.Filter.PublicID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 1, Input: reordered}); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("expected stale version rejection, got %v", err)
	}

	// Retirer une option encore choisie par un produit est refusé.
	withoutChosen := reordered
	withoutChosen.Options = []OptionInput{{PublicID: created.Filter.Options[0].PublicID, Title: "Coton bio"}}
	if _, err = repository.Update(ctx, UpdateCommand{ActorID: actorID, FilterID: created.Filter.PublicID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 2, Input: withoutChosen}); !errors.Is(err, ErrFilterInUse) {
		t.Fatalf("expected used option protection, got %v", err)
	}
	// Une option inventée ou étrangère au filtre est refusée.
	foreign := reordered
	foreign.Options = []OptionInput{{PublicID: uuid.NewString(), Title: "Inconnue"}}
	if _, err = repository.Update(ctx, UpdateCommand{ActorID: actorID, FilterID: created.Filter.PublicID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 2, Input: foreign}); !errors.Is(err, ErrInvalidOption) {
		t.Fatalf("expected foreign option rejection, got %v", err)
	}
	// Le filtre entier ne peut pas être supprimé tant qu'une option sert.
	if _, err = repository.Delete(ctx, DeleteCommand{ActorID: actorID, FilterID: created.Filter.PublicID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 2}); !errors.Is(err, ErrFilterInUse) {
		t.Fatalf("expected filter usage protection, got %v", err)
	}
	// Et la catégorie qui le porte non plus.
	var categoryRestricted bool
	if _, err = pool.Exec(ctx, `DELETE FROM commerce.product_categories WHERE id=$1::uuid`, categoryID); err != nil {
		categoryRestricted = true
	}
	if !categoryRestricted {
		t.Fatal("a category carrying a filter must stay undeletable")
	}

	// Le produit relâche l'option : tout redevient supprimable.
	if _, err = pool.Exec(ctx, `DELETE FROM commerce.product_selected_filter_options WHERE product_id=$1::uuid`, productID); err != nil {
		t.Fatal(err)
	}
	trimmed, err := repository.Update(ctx, UpdateCommand{ActorID: actorID, FilterID: created.Filter.PublicID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 2, Input: withoutChosen})
	if err != nil || len(trimmed.Filter.Options) != 1 || trimmed.Filter.Options[0].Title != "Coton bio" {
		t.Fatalf("unexpected trimmed filter: %#v %v", trimmed, err)
	}

	page, err := repository.List(ctx, Query{Search: marker, CategoryID: categoryID, Locale: "fr", Page: 1, PerPage: 12})
	if err != nil || page.Page.Total != 1 || len(page.Items) != 1 {
		t.Fatalf("unexpected filter page: %#v %v", page, err)
	}
	loaded, err := repository.Find(ctx, created.Filter.PublicID, "fr")
	if err != nil || loaded.Title != reordered.Title || loaded.OptionCount != 1 {
		t.Fatalf("unexpected filter detail: %#v %v", loaded, err)
	}
	options, err := repository.CategoryOptions(ctx, "fr")
	if err != nil {
		t.Fatal(err)
	}
	var seen bool
	for _, option := range options {
		if option.PublicID == categoryID {
			seen = true
		}
	}
	if !seen {
		t.Fatal("the store category must be offered as a filter category")
	}

	deleteKey := uuid.NewString()
	deleted, err := repository.Delete(ctx, DeleteCommand{ActorID: actorID, FilterID: created.Filter.PublicID, IdempotencyKey: deleteKey, ExpectedVersion: 3})
	if err != nil || deleted.FilterID != created.Filter.PublicID {
		t.Fatalf("unexpected deletion: %#v %v", deleted, err)
	}
	deleteReplay, err := repository.Delete(ctx, DeleteCommand{ActorID: actorID, FilterID: created.Filter.PublicID, IdempotencyKey: deleteKey, ExpectedVersion: 3})
	if err != nil || !deleteReplay.Reused {
		t.Fatalf("expected delete replay: %#v %v", deleteReplay, err)
	}

	var audits, events, unsafe int
	err = pool.QueryRow(ctx, `SELECT
(SELECT count(*)::int FROM platform.audit_events WHERE actor_public_id=$1::uuid AND resource_type='store_filter'),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='store_filter' AND aggregate_id=ANY($2::text[])),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='store_filter' AND aggregate_id=ANY($2::text[]) AND (payload::text ILIKE '%coton%' OR payload::text ILIKE '%lin%' OR payload::text ILIKE '%laine%' OR payload::text ILIKE '%matière%' OR payload::text ILIKE '%qa%'))`, actorID, filterIDs).Scan(&audits, &events, &unsafe)
	if err != nil {
		t.Fatal(err)
	}
	if audits != 4 || events != 4 || unsafe != 0 {
		t.Fatalf("unexpected governance counts: %d/%d/%d", audits, events, unsafe)
	}
}
