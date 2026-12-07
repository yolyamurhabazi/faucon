package storespecifications

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestStoreSpecificationLifecycleProtectsValuesUsedByProducts(t *testing.T) {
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
	firstCategory, secondCategory := uuid.NewString(), uuid.NewString()
	productID, selectedID := uuid.NewString(), uuid.NewString()
	specificationIDs := make([]string, 0, 2)

	if _, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,'QA Store Specification Administrator','active',true)`, actorID, "store-specification-admin-"+marker+"@example.test"); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO identity.account_credentials(account_id,auth_version) VALUES($1::uuid,1)`, actorID); err != nil {
		t.Fatal(err)
	}
	for index, id := range []string{firstCategory, secondCategory} {
		if _, err = pool.Exec(ctx, `INSERT INTO commerce.product_categories(id,slug,enabled,display_order,icon,created_by) VALUES($1::uuid,$2,true,$3,'shopping-bag',$4::uuid)`, id, "qa-spec-category-"+marker+"-"+uuid.NewString()[:4], index+1, actorID); err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, `INSERT INTO commerce.product_category_translations(category_id,locale,title,subtitle) VALUES($1::uuid,'fr',$2,'Sous-titre QA')`, id, "Rayon spec QA "+marker+" "+uuid.NewString()[:4]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = pool.Exec(ctx, `INSERT INTO commerce.products(id,creator_account_id,category_id,slug,product_type,status,currency,unlimited_inventory,created_at,updated_at) VALUES($1::uuid,$2::uuid,$3::uuid,$4,'virtual','draft','EUR',true,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, productID, actorID, firstCategory, "qa-spec-product-"+marker); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.product_selected_specifications WHERE product_id=$1::uuid`, productID)
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.products WHERE id=$1::uuid`, productID)
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.product_specifications WHERE id=ANY($1::uuid[])`, specificationIDs)
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.product_categories WHERE id=ANY($1::uuid[])`, []string{firstCategory, secondCategory})
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.audit_events WHERE actor_public_id=$1::uuid`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.outbox_events WHERE aggregate_type='store_specification' AND aggregate_id=ANY($1::text[])`, specificationIDs)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.idempotency_keys WHERE owner_public_id=$1::uuid`, actorID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.accounts WHERE id=$1::uuid`, actorID)
	}()

	repository := NewPostgresRepository(pool)

	// Les refus purement structurels, avant toute écriture.
	rejections := map[string]Input{
		"type inconnu":          {InputType: "number", Locale: "fr", Title: "Invalide", CategoryIDs: []string{firstCategory}},
		"aucune catégorie":      {InputType: InputTextarea, Locale: "fr", Title: "Invalide", CategoryIDs: nil},
		"multi sans valeur":     {InputType: InputMultiValue, Locale: "fr", Title: "Invalide", CategoryIDs: []string{firstCategory}},
		"textarea avec valeurs": {InputType: InputTextarea, Locale: "fr", Title: "Invalide", CategoryIDs: []string{firstCategory}, MultiValues: []MultiValueInput{{Title: "X"}}},
		"catégorie inconnue":    {InputType: InputTextarea, Locale: "fr", Title: "Invalide", CategoryIDs: []string{uuid.NewString()}},
	}
	for name, candidate := range rejections {
		if _, err = repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: uuid.NewString(), Input: candidate}); err == nil {
			t.Fatalf("%s aurait dû être refusé", name)
		}
	}

	input := Input{
		InputType:   InputMultiValue,
		Locale:      "fr",
		Title:       "Taille " + marker,
		CategoryIDs: []string{firstCategory, secondCategory},
		MultiValues: []MultiValueInput{{Title: "S"}, {Title: "M"}, {Title: "L"}},
	}
	createKey := uuid.NewString()
	created, err := repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: createKey, Input: input})
	if err != nil {
		t.Fatal(err)
	}
	specificationIDs = append(specificationIDs, created.Specification.PublicID)
	if created.Specification.Version != 1 || created.Specification.LegacyID >= 0 || created.Specification.InputType != InputMultiValue {
		t.Fatalf("unexpected specification: %#v", created.Specification)
	}
	if created.Specification.CategoryCount != 2 || len(created.Specification.Categories) != 2 {
		t.Fatalf("unexpected categories: %#v", created.Specification.Categories)
	}
	if created.Specification.MultiValueCount != 3 || len(created.Specification.MultiValues) != 3 || created.Specification.UsageCount != 0 {
		t.Fatalf("unexpected values: %#v", created.Specification.MultiValues)
	}
	for index, value := range created.Specification.MultiValues {
		if value.DisplayOrder != index+1 || value.Title != input.MultiValues[index].Title {
			t.Fatalf("unexpected value %d: %#v", index, value)
		}
	}

	replay, err := repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: createKey, Input: input})
	if err != nil || !replay.Reused || replay.Specification.PublicID != created.Specification.PublicID {
		t.Fatalf("expected exact create replay: %#v %v", replay, err)
	}
	if _, err = repository.Create(ctx, CreateCommand{ActorID: actorID, IdempotencyKey: createKey, Input: Input{InputType: InputTextarea, Locale: "fr", Title: "Autre", CategoryIDs: []string{firstCategory}}}); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected divergent create rejection, got %v", err)
	}

	// Un produit renseigne la spécification et choisit la deuxième valeur.
	chosen := created.Specification.MultiValues[1].PublicID
	if _, err = pool.Exec(ctx, `INSERT INTO commerce.product_selected_specifications(id,product_id,specification_id,input_type,allow_selection,enabled) VALUES($1::uuid,$2::uuid,$3::uuid,$4,true,true)`, selectedID, productID, created.Specification.PublicID, InputMultiValue); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO commerce.product_selected_specification_multi_values(selected_specification_id,multi_value_id) VALUES($1::uuid,$2::uuid)`, selectedID, chosen); err != nil {
		t.Fatal(err)
	}

	// Réordonner et renommer reste permis, y compris la valeur choisie.
	reordered := input
	reordered.Title = "Taille actualisée " + marker
	reordered.CategoryIDs = []string{secondCategory}
	reordered.MultiValues = []MultiValueInput{
		{PublicID: chosen, Title: "Medium"},
		{PublicID: created.Specification.MultiValues[0].PublicID, Title: "Small"},
		{PublicID: created.Specification.MultiValues[2].PublicID, Title: "Large"},
	}
	updateKey := uuid.NewString()
	updated, err := repository.Update(ctx, UpdateCommand{ActorID: actorID, SpecificationID: created.Specification.PublicID, IdempotencyKey: updateKey, ExpectedVersion: 1, Input: reordered})
	if err != nil || updated.Specification.Version != 2 {
		t.Fatalf("unexpected update: %#v %v", updated, err)
	}
	if updated.Specification.CategoryCount != 1 || updated.Specification.Categories[0].PublicID != secondCategory {
		t.Fatalf("categories were not replaced: %#v", updated.Specification.Categories)
	}
	if updated.Specification.MultiValues[0].PublicID != chosen || updated.Specification.MultiValues[0].Title != "Medium" || updated.Specification.MultiValues[0].UsageCount != 1 {
		t.Fatalf("reordering lost the chosen value: %#v", updated.Specification.MultiValues)
	}
	if updated.Specification.UsageCount != 1 {
		t.Fatalf("unexpected usage: %d", updated.Specification.UsageCount)
	}
	updateReplay, err := repository.Update(ctx, UpdateCommand{ActorID: actorID, SpecificationID: created.Specification.PublicID, IdempotencyKey: updateKey, ExpectedVersion: 1, Input: reordered})
	if err != nil || !updateReplay.Reused || updateReplay.Specification.Version != 2 {
		t.Fatalf("expected update replay: %#v %v", updateReplay, err)
	}
	if _, err = repository.Update(ctx, UpdateCommand{ActorID: actorID, SpecificationID: created.Specification.PublicID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 1, Input: reordered}); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("expected stale version rejection, got %v", err)
	}

	// Retirer la valeur choisie est refusé.
	trimmed := reordered
	trimmed.MultiValues = []MultiValueInput{{PublicID: created.Specification.MultiValues[0].PublicID, Title: "Small"}}
	if _, err = repository.Update(ctx, UpdateCommand{ActorID: actorID, SpecificationID: created.Specification.PublicID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 2, Input: trimmed}); !errors.Is(err, ErrSpecificationInUse) {
		t.Fatalf("expected used value protection, got %v", err)
	}
	// Basculer en textarea alors qu'un produit a renseigné des valeurs multiples est refusé.
	switched := Input{InputType: InputTextarea, Locale: "fr", Title: reordered.Title, CategoryIDs: []string{secondCategory}}
	if _, err = repository.Update(ctx, UpdateCommand{ActorID: actorID, SpecificationID: created.Specification.PublicID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 2, Input: switched}); !errors.Is(err, ErrInputTypeMismatch) {
		t.Fatalf("expected input type protection, got %v", err)
	}
	// Une valeur étrangère est refusée.
	foreign := reordered
	foreign.MultiValues = []MultiValueInput{{PublicID: uuid.NewString(), Title: "Inconnue"}}
	if _, err = repository.Update(ctx, UpdateCommand{ActorID: actorID, SpecificationID: created.Specification.PublicID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 2, Input: foreign}); !errors.Is(err, ErrInvalidMultiValue) {
		t.Fatalf("expected foreign value rejection, got %v", err)
	}
	// La spécification entière est protégée, et la catégorie rattachée aussi.
	if _, err = repository.Delete(ctx, DeleteCommand{ActorID: actorID, SpecificationID: created.Specification.PublicID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 2}); !errors.Is(err, ErrSpecificationInUse) {
		t.Fatalf("expected specification usage protection, got %v", err)
	}
	var categoryRestricted bool
	if _, err = pool.Exec(ctx, `DELETE FROM commerce.product_categories WHERE id=$1::uuid`, secondCategory); err != nil {
		categoryRestricted = true
	}
	if !categoryRestricted {
		t.Fatal("a category attached to a specification must stay undeletable")
	}

	// Le produit relâche tout : la spécification redevient modifiable.
	if _, err = pool.Exec(ctx, `DELETE FROM commerce.product_selected_specifications WHERE id=$1::uuid`, selectedID); err != nil {
		t.Fatal(err)
	}
	final, err := repository.Update(ctx, UpdateCommand{ActorID: actorID, SpecificationID: created.Specification.PublicID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 2, Input: switched})
	if err != nil || final.Specification.Version != 3 || final.Specification.InputType != InputTextarea || final.Specification.MultiValueCount != 0 {
		t.Fatalf("unexpected switch to textarea: %#v %v", final, err)
	}

	page, err := repository.List(ctx, Query{Search: marker, CategoryID: secondCategory, InputType: InputTextarea, Locale: "fr", Page: 1, PerPage: 12})
	if err != nil || page.Page.Total != 1 || len(page.Items) != 1 {
		t.Fatalf("unexpected specification page: %#v %v", page, err)
	}
	empty, err := repository.List(ctx, Query{Search: marker, InputType: InputMultiValue, Locale: "fr", Page: 1, PerPage: 12})
	if err != nil || empty.Page.Total != 0 {
		t.Fatalf("input type filter is wrong: %#v %v", empty, err)
	}
	loaded, err := repository.Find(ctx, created.Specification.PublicID, "fr")
	if err != nil || loaded.Title != switched.Title || loaded.MultiValueCount != 0 {
		t.Fatalf("unexpected detail: %#v %v", loaded, err)
	}

	deleteKey := uuid.NewString()
	deleted, err := repository.Delete(ctx, DeleteCommand{ActorID: actorID, SpecificationID: created.Specification.PublicID, IdempotencyKey: deleteKey, ExpectedVersion: 3})
	if err != nil || deleted.SpecificationID != created.Specification.PublicID {
		t.Fatalf("unexpected deletion: %#v %v", deleted, err)
	}
	deleteReplay, err := repository.Delete(ctx, DeleteCommand{ActorID: actorID, SpecificationID: created.Specification.PublicID, IdempotencyKey: deleteKey, ExpectedVersion: 3})
	if err != nil || !deleteReplay.Reused {
		t.Fatalf("expected delete replay: %#v %v", deleteReplay, err)
	}

	var audits, events, unsafe int
	err = pool.QueryRow(ctx, `SELECT
(SELECT count(*)::int FROM platform.audit_events WHERE actor_public_id=$1::uuid AND resource_type='store_specification'),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='store_specification' AND aggregate_id=ANY($2::text[])),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='store_specification' AND aggregate_id=ANY($2::text[]) AND (payload::text ILIKE '%taille%' OR payload::text ILIKE '%medium%' OR payload::text ILIKE '%small%' OR payload::text ILIKE '%qa%'))`, actorID, specificationIDs).Scan(&audits, &events, &unsafe)
	if err != nil {
		t.Fatal(err)
	}
	if audits != 4 || events != 4 || unsafe != 0 {
		t.Fatalf("unexpected governance counts: %d/%d/%d", audits, events, unsafe)
	}
}
