package storesettings

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestStoreSettingsAreTypedAndBounded(t *testing.T) {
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
	categoryID := uuid.NewString()
	publishedID, draftID := uuid.NewString(), uuid.NewString()

	for _, account := range []struct{ id, name string }{{adminID, "Admin reglages QA " + marker}, {sellerID, "Vendeur reglages QA " + marker}} {
		if _, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,$3,'active',true)`,
			account.id, "store-settings-"+account.id[:8]+"-"+marker+"@example.test", account.name); err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, `INSERT INTO identity.account_credentials(account_id,auth_version) VALUES($1::uuid,1)`, account.id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = pool.Exec(ctx, `INSERT INTO commerce.product_categories(id,slug,enabled,display_order,icon,created_by) VALUES($1::uuid,$2,true,1,'shopping-bag',$3::uuid)`,
		categoryID, "qa-settings-category-"+marker, adminID); err != nil {
		t.Fatal(err)
	}
	// Un produit publie et un brouillon : seul le premier peut etre mis en
	// avant, la ou la source offrait les deux.
	for _, product := range []struct {
		id, slug, status, published string
	}{
		{publishedID, "qa-settings-published-" + marker, "active", "CURRENT_TIMESTAMP"},
		{draftID, "qa-settings-draft-" + marker, "draft", "NULL"},
	} {
		if _, err = pool.Exec(ctx, `INSERT INTO commerce.products(id,creator_account_id,category_id,slug,product_type,status,currency,price_minor,unlimited_inventory,published_at,created_at,updated_at)
VALUES($1::uuid,$2::uuid,$3::uuid,$4,'virtual',$5,'EUR',4900,true,`+product.published+`,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`,
			product.id, sellerID, categoryID, product.slug, product.status); err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, `INSERT INTO commerce.product_translations(product_id,locale,title,summary,description) VALUES($1::uuid,'fr',$2,'Resume','Description')`,
			product.id, "Produit reglages QA "+marker+" "+product.status); err != nil {
			t.Fatal(err)
		}
	}

	// Les reglages sont un singleton : le test restaure son etat de depart.
	before, err := scanSettings(pool.QueryRow(ctx, settingsSelect))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.store_featured_products`)
		_, _ = pool.Exec(cleanup, `UPDATE commerce.store_settings SET
storefront_enabled=$1,virtual_commission_basis_points=$2,physical_commission_basis_points=$3,
tax_basis_points=$4,allow_virtual_products=$5,allow_physical_products=$6,
shipping_tracking_url=NULLIF($7,''),show_address_in_cart=$8,address_is_optional=$9,reviews_enabled=$10,
administration_version=$11,updated_by=NULL WHERE id=1`,
			before.StorefrontEnabled, before.VirtualCommissionBasisPoints, before.PhysicalCommissionBasisPoints,
			before.TaxBasisPoints, before.AllowVirtualProducts, before.AllowPhysicalProducts,
			before.ShippingTrackingURL, before.ShowAddressInCart, before.AddressIsOptional,
			before.ReviewsEnabled, before.Version)
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.products WHERE creator_account_id=$1::uuid`, sellerID)
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.product_categories WHERE id=$1::uuid`, categoryID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.outbox_events WHERE aggregate_type IN ('store_settings','store_category')`)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.audit_events WHERE actor_public_id=$1::uuid`, adminID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.idempotency_keys WHERE owner_public_id=$1::uuid`, adminID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, []string{adminID, sellerID})
	}()

	repository := NewPostgresRepository(pool)

	// La ligne unique existe deja : l'ecran la lit sans avoir a la creer.
	workspace, err := repository.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if workspace.Settings.Version < 1 {
		t.Fatalf("the singleton must exist with its defaults: %#v", workspace.Settings)
	}

	valid := Input{
		StorefrontEnabled: true, VirtualCommissionBasisPoints: 1500, PhysicalCommissionBasisPoints: 2000,
		TaxBasisPoints: 550, AllowVirtualProducts: true, AllowPhysicalProducts: true,
		ShippingTrackingURL: "https://suivi.example.test/colis", ShowAddressInCart: true,
		AddressIsOptional: true, ReviewsEnabled: true,
	}
	updated, err := repository.Update(ctx, UpdateCommand{ActorID: adminID, IdempotencyKey: uuid.NewString(),
		ExpectedVersion: workspace.Settings.Version, Input: valid})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Settings.Version != workspace.Settings.Version+1 || updated.Settings.TaxBasisPoints != 550 {
		t.Fatalf("unexpected updated settings: %#v", updated.Settings)
	}
	// Un taux reste un entier en points de base : 5,5 % s'exprime, la ou la
	// source ne stockait que des pourcentages entiers.
	if updated.Settings.VirtualCommissionBasisPoints != 1500 || updated.Settings.UpdatedBy != adminID {
		t.Fatalf("unexpected rates or author: %#v", updated.Settings)
	}

	// Entrees invalides, refusees avant toute ecriture.
	for name, input := range map[string]Input{
		"negative rate":     {VirtualCommissionBasisPoints: -1, AllowVirtualProducts: true, ShowAddressInCart: true},
		"rate over hundred": {TaxBasisPoints: 10001, AllowVirtualProducts: true, ShowAddressInCart: true},
		"no product type":   {AllowVirtualProducts: false, AllowPhysicalProducts: false, ShowAddressInCart: true},
		"optional hidden":   {AllowVirtualProducts: true, ShowAddressInCart: false, AddressIsOptional: true},
		"javascript url":    {AllowVirtualProducts: true, ShowAddressInCart: true, ShippingTrackingURL: "javascript:alert(1)"},
		"relative url":      {AllowVirtualProducts: true, ShowAddressInCart: true, ShippingTrackingURL: "/suivi"},
		"url without host":  {AllowVirtualProducts: true, ShowAddressInCart: true, ShippingTrackingURL: "https://"},
	} {
		if _, err = repository.Update(ctx, UpdateCommand{ActorID: adminID, IdempotencyKey: uuid.NewString(),
			ExpectedVersion: updated.Settings.Version, Input: input}); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("%s must be refused, got %v", name, err)
		}
	}

	// Version perimee refusee, et rejeu exact.
	if _, err = repository.Update(ctx, UpdateCommand{ActorID: adminID, IdempotencyKey: uuid.NewString(),
		ExpectedVersion: workspace.Settings.Version, Input: valid}); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("a stale version must be refused, got %v", err)
	}
	replayKey := uuid.NewString()
	first, err := repository.Update(ctx, UpdateCommand{ActorID: adminID, IdempotencyKey: replayKey,
		ExpectedVersion: updated.Settings.Version, Input: valid})
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := repository.Update(ctx, UpdateCommand{ActorID: adminID, IdempotencyKey: replayKey,
		ExpectedVersion: updated.Settings.Version, Input: valid})
	if err != nil || !replayed.Reused || replayed.Settings.Version != first.Settings.Version {
		t.Fatalf("replay must be exact: %#v %v", replayed, err)
	}

	// Mise en avant : seul un produit publie est eligible.
	if _, err = repository.SetFeatured(ctx, FeatureCommand{ActorID: adminID, IdempotencyKey: uuid.NewString(),
		ProductIDs: []string{draftID}}); !errors.Is(err, ErrInvalidProduct) {
		t.Fatalf("a draft product must not be featured, got %v", err)
	}
	if _, err = repository.SetFeatured(ctx, FeatureCommand{ActorID: adminID, IdempotencyKey: uuid.NewString(),
		ProductIDs: []string{publishedID, publishedID}}); !errors.Is(err, ErrInvalidProduct) {
		t.Fatalf("a repeated product must be refused, got %v", err)
	}
	featureKey := uuid.NewString()
	featured, err := repository.SetFeatured(ctx, FeatureCommand{ActorID: adminID, IdempotencyKey: featureKey,
		ProductIDs: []string{publishedID}})
	if err != nil {
		t.Fatal(err)
	}
	if len(featured.Featured) != 1 || featured.Featured[0].PublicID != publishedID || featured.Featured[0].DisplayOrder != 1 {
		t.Fatalf("unexpected featured selection: %#v", featured.Featured)
	}
	replayedFeature, err := repository.SetFeatured(ctx, FeatureCommand{ActorID: adminID, IdempotencyKey: featureKey,
		ProductIDs: []string{publishedID}})
	if err != nil || !replayedFeature.Reused {
		t.Fatalf("featured replay must be exact: %#v %v", replayedFeature, err)
	}

	// La selection remplace l'etat entier : poser une liste vide la vide.
	emptied, err := repository.SetFeatured(ctx, FeatureCommand{ActorID: adminID, IdempotencyKey: uuid.NewString(), ProductIDs: []string{}})
	if err != nil || len(emptied.Featured) != 0 {
		t.Fatalf("an empty selection must empty the shelf: %#v %v", emptied.Featured, err)
	}

	// Les produits offerts au choix n'incluent pas le brouillon.
	options, err := repository.Featured(ctx, "Produit reglages QA "+marker)
	if err != nil {
		t.Fatal(err)
	}
	var sawPublished, sawDraft bool
	for _, option := range options.Options {
		if option.PublicID == publishedID {
			sawPublished = true
		}
		if option.PublicID == draftID {
			sawDraft = true
		}
	}
	if !sawPublished || sawDraft {
		t.Fatalf("only a published product is eligible: published=%t draft=%t", sawPublished, sawDraft)
	}

	// Journal complet, sans donnee personnelle ni URL de suivi.
	var audits, outbox, leaked int
	if err = pool.QueryRow(ctx, `SELECT
(SELECT count(*)::int FROM platform.audit_events WHERE actor_public_id=$1::uuid AND resource_type='store_settings'),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='store_settings'),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='store_settings' AND payload::text ILIKE '%suivi.example.test%')`, adminID).
		Scan(&audits, &outbox, &leaked); err != nil {
		t.Fatal(err)
	}
	if audits != 4 || outbox != 4 || leaked != 0 {
		t.Fatalf("unexpected journal: %d audits, %d outbox, %d leaked", audits, outbox, leaked)
	}
}
