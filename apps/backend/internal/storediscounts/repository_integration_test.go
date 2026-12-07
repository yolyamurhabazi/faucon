package storediscounts

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestStoreDiscountAdministrationHoldsTheOverlapInvariant(t *testing.T) {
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

	marker := uuid.NewString()[:8]
	adminID, sellerID := uuid.NewString(), uuid.NewString()
	categoryID, productID, otherProductID := uuid.NewString(), uuid.NewString(), uuid.NewString()

	for _, account := range []struct{ id, name string }{{adminID, "Admin remises QA " + marker}, {sellerID, "Vendeur remises QA " + marker}} {
		if _, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,$3,'active',true)`,
			account.id, "store-discount-"+account.id[:8]+"-"+marker+"@example.test", account.name); err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, `INSERT INTO identity.account_credentials(account_id,auth_version) VALUES($1::uuid,1)`, account.id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = pool.Exec(ctx, `INSERT INTO commerce.product_categories(id,slug,enabled,display_order,icon,created_by) VALUES($1::uuid,$2,true,1,'shopping-bag',$3::uuid)`,
		categoryID, "qa-discount-category-"+marker, adminID); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO commerce.product_category_translations(category_id,locale,title,subtitle) VALUES($1::uuid,'fr',$2,'Sous-titre QA')`,
		categoryID, "Rayon remises QA "+marker); err != nil {
		t.Fatal(err)
	}
	for index, product := range []string{productID, otherProductID} {
		if _, err = pool.Exec(ctx, `INSERT INTO commerce.products(id,creator_account_id,category_id,slug,product_type,status,currency,price_minor,unlimited_inventory,published_at,created_at,updated_at)
VALUES($1::uuid,$2::uuid,$3::uuid,$4,'virtual','active','EUR',$5,true,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`,
			product, sellerID, categoryID, "qa-discount-product-"+marker+"-"+string(rune('a'+index)), 10_000+index); err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, `INSERT INTO commerce.product_translations(product_id,locale,title) VALUES($1::uuid,'fr',$2)`,
			product, "Produit remise QA "+marker+" "+string(rune('a'+index))); err != nil {
			t.Fatal(err)
		}
	}

	defer func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.product_discounts WHERE product_id=ANY($1::uuid[])`, []string{productID, otherProductID})
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.products WHERE id=ANY($1::uuid[])`, []string{productID, otherProductID})
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.product_categories WHERE id=$1::uuid`, categoryID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.outbox_events WHERE aggregate_type IN ('store_discount','store_category')`)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.audit_events WHERE actor_public_id=$1::uuid`, adminID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.idempotency_keys WHERE owner_public_id=$1::uuid`, adminID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, []string{adminID, sellerID})
	}()

	repository := NewPostgresRepository(pool)
	now := time.Now().UTC().Truncate(time.Second)
	cap5 := 5

	// Création d'une remise active, en cours.
	created, err := repository.Create(ctx, CreateCommand{ActorID: adminID, IdempotencyKey: uuid.NewString(), Input: Input{
		ProductID: productID, Name: "Soldes QA " + marker, Percent: 25, UsageCap: &cap5, Status: "active",
		StartsAt: now.Add(-time.Hour), EndsAt: now.Add(24 * time.Hour),
	}})
	if err != nil {
		t.Fatal(err)
	}
	if created.Discount.Percent != 25 || created.Discount.Version != 1 || !created.Discount.Live {
		t.Fatalf("unexpected created discount: %#v", created.Discount)
	}
	// 10 000 moins 25 % vaut 7 500, en entiers.
	if created.Discount.PriceMinor != 10_000 || created.Discount.DiscountedPriceMinor != 7_500 {
		t.Fatalf("discounted price must be computed in minor units: %#v", created.Discount)
	}
	if created.Discount.RemainingUses == nil || *created.Discount.RemainingUses != 5 || created.Discount.UsageCount != 0 {
		t.Fatalf("unexpected usage figures: %#v", created.Discount)
	}

	// Une seconde remise active chevauchant la première est refusée — c'est
	// précisément ce que Laravel laissait passer à la mise à jour.
	_, err = repository.Create(ctx, CreateCommand{ActorID: adminID, IdempotencyKey: uuid.NewString(), Input: Input{
		ProductID: productID, Percent: 40, Status: "active",
		StartsAt: now.Add(2 * time.Hour), EndsAt: now.Add(48 * time.Hour),
	}})
	if !errors.Is(err, ErrActiveOverlap) {
		t.Fatalf("an overlapping active discount must be refused, got %v", err)
	}

	// Inactive, le chevauchement est permis : la contrainte ne porte que sur
	// les remises actives, comme la vitrine.
	inactive, err := repository.Create(ctx, CreateCommand{ActorID: adminID, IdempotencyKey: uuid.NewString(), Input: Input{
		ProductID: productID, Percent: 40, Status: "inactive",
		StartsAt: now.Add(2 * time.Hour), EndsAt: now.Add(48 * time.Hour),
	}})
	if err != nil {
		t.Fatalf("an inactive discount may overlap: %v", err)
	}
	if inactive.Discount.Live {
		t.Fatalf("an inactive discount is never live: %#v", inactive.Discount)
	}

	// L'activer ferait deux remises actives chevauchantes : refusé aussi à la
	// mise à jour, là où Laravel ne contrôlait rien.
	_, err = repository.Update(ctx, UpdateCommand{ActorID: adminID, DiscountID: inactive.Discount.PublicID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 1, Input: Input{
		ProductID: productID, Percent: 40, Status: "active",
		StartsAt: now.Add(2 * time.Hour), EndsAt: now.Add(48 * time.Hour),
	}})
	if !errors.Is(err, ErrActiveOverlap) {
		t.Fatalf("activating an overlapping discount must be refused, got %v", err)
	}

	// Déplacée après la première, elle devient activable.
	moved, err := repository.Update(ctx, UpdateCommand{ActorID: adminID, DiscountID: inactive.Discount.PublicID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 1, Input: Input{
		ProductID: productID, Percent: 40, Status: "active",
		StartsAt: now.Add(25 * time.Hour), EndsAt: now.Add(48 * time.Hour),
	}})
	if err != nil {
		t.Fatalf("a discount after the first must be accepted: %v", err)
	}
	if moved.Discount.Version != 2 || moved.Discount.Live {
		t.Fatalf("a scheduled discount is not live yet: %#v", moved.Discount)
	}

	// Version périmée refusée.
	_, err = repository.Update(ctx, UpdateCommand{ActorID: adminID, DiscountID: moved.Discount.PublicID, IdempotencyKey: uuid.NewString(), ExpectedVersion: 1, Input: Input{
		ProductID: productID, Percent: 10, Status: "inactive", StartsAt: now.Add(25 * time.Hour), EndsAt: now.Add(48 * time.Hour),
	}})
	if !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("a stale version must be refused, got %v", err)
	}

	// Rejeu exact d'une création.
	replayKey := uuid.NewString()
	first, err := repository.Create(ctx, CreateCommand{ActorID: adminID, IdempotencyKey: replayKey, Input: Input{
		ProductID: otherProductID, Percent: 15, Status: "active", StartsAt: now, EndsAt: now.Add(time.Hour),
	}})
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := repository.Create(ctx, CreateCommand{ActorID: adminID, IdempotencyKey: replayKey, Input: Input{
		ProductID: otherProductID, Percent: 15, Status: "active", StartsAt: now, EndsAt: now.Add(time.Hour),
	}})
	if err != nil || !replayed.Reused || replayed.Discount.PublicID != first.Discount.PublicID {
		t.Fatalf("replay must be exact: %#v %v", replayed, err)
	}
	// La même clé pour une autre requête est un conflit.
	_, err = repository.Create(ctx, CreateCommand{ActorID: adminID, IdempotencyKey: replayKey, Input: Input{
		ProductID: otherProductID, Percent: 16, Status: "active", StartsAt: now, EndsAt: now.Add(time.Hour),
	}})
	if !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("a reused key with another body must conflict, got %v", err)
	}

	// Entrées invalides, sans toucher la base.
	for name, input := range map[string]Input{
		"percent zero":      {ProductID: productID, Percent: 0, Status: "active", StartsAt: now, EndsAt: now.Add(time.Hour)},
		"percent over":      {ProductID: productID, Percent: 101, Status: "active", StartsAt: now, EndsAt: now.Add(time.Hour)},
		"inverted window":   {ProductID: productID, Percent: 10, Status: "active", StartsAt: now.Add(time.Hour), EndsAt: now},
		"empty window":      {ProductID: productID, Percent: 10, Status: "active", StartsAt: now, EndsAt: now},
		"unknown status":    {ProductID: productID, Percent: 10, Status: "archived", StartsAt: now, EndsAt: now.Add(time.Hour)},
		"unknown product":   {ProductID: uuid.NewString(), Percent: 10, Status: "active", StartsAt: now, EndsAt: now.Add(time.Hour)},
		"malformed product": {ProductID: "pas-un-uuid", Percent: 10, Status: "active", StartsAt: now, EndsAt: now.Add(time.Hour)},
	} {
		if _, err = repository.Create(ctx, CreateCommand{ActorID: adminID, IdempotencyKey: uuid.NewString(), Input: input}); err == nil {
			t.Fatalf("%s must be refused", name)
		}
	}

	// Le plafond épuisé éteint la remise sans la désactiver : c'est la règle
	// de la source, qui comptait les ventes non remboursées.
	orderID, orderItemID := uuid.NewString(), uuid.NewString()
	if _, err = pool.Exec(ctx, `INSERT INTO commerce.orders(id,account_id,status,currency,subtotal_minor,total_minor,cart_fingerprint,expires_at,paid_at)
VALUES($1::uuid,$2::uuid,'paid','EUR',7500,7500,$3,CURRENT_TIMESTAMP+INTERVAL '1 day',CURRENT_TIMESTAMP)`, orderID, adminID, "qa-discount-"+marker); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO commerce.order_items(id,order_id,item_kind,product_id,product_type_snapshot,seller_account_id,title_snapshot,quantity,unit_price_minor,subtotal_minor,total_minor,product_discount_id)
VALUES($1::uuid,$2::uuid,'product',$3::uuid,'virtual',$4::uuid,'Produit QA',1,7500,7500,7500,$5::uuid)`,
		orderItemID, orderID, productID, sellerID, created.Discount.PublicID); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO commerce.sales(buyer_account_id,seller_account_id,product_id,product_type_snapshot,item_kind,payment_method,status,currency,amount_minor,discount_minor,tax_minor,commission_minor,total_minor,seller_net_minor,sold_at,order_id,order_item_id)
VALUES($1::uuid,$2::uuid,$3::uuid,'virtual','product','offline','active','EUR',10000,2500,0,0,7500,7500,CURRENT_TIMESTAMP,$4::uuid,$5::uuid)`,
		adminID, sellerID, productID, orderID, orderItemID); err != nil {
		t.Fatal(err)
	}
	consumed, err := repository.Find(ctx, created.Discount.PublicID)
	if err != nil {
		t.Fatal(err)
	}
	if consumed.UsageCount != 1 || consumed.RemainingUses == nil || *consumed.RemainingUses != 4 || !consumed.Live {
		t.Fatalf("one redemption must be counted: %#v", consumed)
	}

	// Une remise déjà consommée ne se supprime plus : la vente la référence.
	_, err = repository.Delete(ctx, DeleteCommand{ActorID: adminID, DiscountID: created.Discount.PublicID, IdempotencyKey: uuid.NewString(), ExpectedVersion: consumed.Version})
	if !errors.Is(err, ErrDiscountConsumed) {
		t.Fatalf("a consumed discount must not be deleted, got %v", err)
	}

	// Une remise jamais consommée se supprime, et le rejeu est exact.
	deleteKey := uuid.NewString()
	deleted, err := repository.Delete(ctx, DeleteCommand{ActorID: adminID, DiscountID: moved.Discount.PublicID, IdempotencyKey: deleteKey, ExpectedVersion: 2})
	if err != nil || deleted.DiscountID != moved.Discount.PublicID || deleted.ProductID != productID {
		t.Fatalf("unexpected deletion: %#v %v", deleted, err)
	}
	replayedDeletion, err := repository.Delete(ctx, DeleteCommand{ActorID: adminID, DiscountID: moved.Discount.PublicID, IdempotencyKey: deleteKey, ExpectedVersion: 2})
	if err != nil || !replayedDeletion.Reused {
		t.Fatalf("deletion replay must be exact: %#v %v", replayedDeletion, err)
	}
	if _, err = repository.Find(ctx, moved.Discount.PublicID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a deleted discount must be gone, got %v", err)
	}

	// Filtres et tri.
	page, err := repository.List(ctx, Query{Search: marker, Page: 1, PerPage: 10})
	if err != nil {
		t.Fatal(err)
	}
	if page.Page.Total != 2 {
		t.Fatalf("two discounts must remain: %#v", page.Page)
	}
	byStatus, err := repository.List(ctx, Query{Search: marker, Status: "inactive", Page: 1, PerPage: 10})
	if err != nil || byStatus.Page.Total != 0 {
		t.Fatalf("no inactive discount remains: %#v %v", byStatus.Page, err)
	}
	byProduct, err := repository.List(ctx, Query{Product: productID, Page: 1, PerPage: 10})
	if err != nil || byProduct.Page.Total != 1 {
		t.Fatalf("product filter is wrong: %#v %v", byProduct.Page, err)
	}
	sorted, err := repository.List(ctx, Query{Search: marker, Sort: "percent_asc", Page: 1, PerPage: 10})
	if err != nil || len(sorted.Items) != 2 || sorted.Items[0].Percent > sorted.Items[1].Percent {
		t.Fatalf("percent_asc is wrong: %#v %v", sorted.Items, err)
	}
	if sorted.Summary.Total < 2 || sorted.Summary.Live < 2 {
		t.Fatalf("unexpected summary: %#v", sorted.Summary)
	}

	// Les produits proposés disent lesquels portent déjà une remise active.
	options, err := repository.ProductOptions(ctx, "Produit remise QA "+marker)
	if err != nil {
		t.Fatal(err)
	}
	var flagged int
	for _, option := range options {
		if option.ActiveDiscount {
			flagged++
		}
	}
	if len(options) != 2 || flagged != 2 {
		t.Fatalf("both products carry an active discount: %d options, %d flagged", len(options), flagged)
	}

	// Journal complet, sans donnée personnelle.
	var audits, outbox, leaked int
	if err = pool.QueryRow(ctx, `SELECT
(SELECT count(*)::int FROM platform.audit_events WHERE actor_public_id=$1::uuid AND resource_type='store_discount'),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='store_discount'),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='store_discount' AND (payload::text ILIKE '%soldes%' OR payload::text ILIKE '%vendeur%' OR payload::text ILIKE '%qa%'))`, adminID).
		Scan(&audits, &outbox, &leaked); err != nil {
		t.Fatal(err)
	}
	if audits != 5 || outbox != 5 || leaked != 0 {
		t.Fatalf("unexpected journal: %d audits, %d outbox, %d leaked", audits, outbox, leaked)
	}

	// Nettoyage final : la vente puis la remise consommée.
	if _, err = pool.Exec(ctx, `DELETE FROM commerce.sales WHERE order_item_id=$1::uuid`, orderItemID); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `DELETE FROM commerce.order_items WHERE id=$1::uuid`, orderItemID); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `DELETE FROM commerce.orders WHERE id=$1::uuid`, orderID); err != nil {
		t.Fatal(err)
	}
}
