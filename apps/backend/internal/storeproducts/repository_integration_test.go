package storeproducts

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestStoreProductAdministrationCoversTheWholeSheet(t *testing.T) {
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
	adminID, sellerID, buyerID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	staffRoleID := uuid.NewString()
	categoryID, otherCategoryID := uuid.NewString(), uuid.NewString()
	filterID, optionID, foreignOptionID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	foreignFilterID := uuid.NewString()
	specificationID, foreignSpecificationID := uuid.NewString(), uuid.NewString()
	multiSpecificationID, multiValueID := uuid.NewString(), uuid.NewString()
	legacyBase := -int64(uuid.New().ID()) - 1_000_000

	for _, account := range []struct{ id, name string }{{adminID, "Admin produits QA " + marker}, {sellerID, "Vendeur produits QA " + marker}, {buyerID, "Acheteur produits QA " + marker}} {
		if _, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,$3,'active',true)`,
			account.id, "store-product-"+account.id[:8]+"-"+marker+"@example.test", account.name); err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, `INSERT INTO identity.account_credentials(account_id,auth_version) VALUES($1::uuid,1)`, account.id); err != nil {
			t.Fatal(err)
		}
	}
	// L'administrateur porte un rôle d'administration : c'est ce qui fait de
	// ses produits des « produits maison ».
	if _, err = pool.Exec(ctx, `INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES($1::uuid,$2,$3,true)`, staffRoleID, legacyBase, "qa_staff_"+marker); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES($1::uuid,$2::uuid,true)`, adminID, staffRoleID); err != nil {
		t.Fatal(err)
	}
	for index, category := range []string{categoryID, otherCategoryID} {
		if _, err = pool.Exec(ctx, `INSERT INTO commerce.product_categories(id,slug,enabled,display_order,icon,created_by) VALUES($1::uuid,$2,true,$3,'shopping-bag',$4::uuid)`,
			category, "qa-product-category-"+marker+"-"+string(rune('a'+index)), index+1, adminID); err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, `INSERT INTO commerce.product_category_translations(category_id,locale,title,subtitle) VALUES($1::uuid,'fr',$2,'Sous-titre QA')`,
			category, "Rayon produits QA "+marker+" "+string(rune('a'+index))); err != nil {
			t.Fatal(err)
		}
	}
	// Un filtre et une option dans la bonne catégorie, et un couple étranger.
	for _, pair := range []struct{ filter, category, option string }{{filterID, categoryID, optionID}, {foreignFilterID, otherCategoryID, foreignOptionID}} {
		if _, err = pool.Exec(ctx, `INSERT INTO commerce.product_filters(id,category_id,created_by) VALUES($1::uuid,$2::uuid,$3::uuid)`, pair.filter, pair.category, adminID); err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, `INSERT INTO commerce.product_filter_translations(filter_id,locale,title) VALUES($1::uuid,'fr',$2)`, pair.filter, "Filtre QA "+marker); err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, `INSERT INTO commerce.product_filter_options(id,filter_id,display_order) VALUES($1::uuid,$2::uuid,1)`, pair.option, pair.filter); err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, `INSERT INTO commerce.product_filter_option_translations(option_id,locale,title) VALUES($1::uuid,'fr',$2)`, pair.option, "Option QA "+marker); err != nil {
			t.Fatal(err)
		}
	}
	// Une spécification texte dans la bonne catégorie, une étrangère, et une
	// à valeurs multiples.
	for _, spec := range []struct {
		id, inputType, category string
	}{{specificationID, "textarea", categoryID}, {foreignSpecificationID, "textarea", otherCategoryID}, {multiSpecificationID, "multi_value", categoryID}} {
		if _, err = pool.Exec(ctx, `INSERT INTO commerce.product_specifications(id,input_type,created_by) VALUES($1::uuid,$2,$3::uuid)`, spec.id, spec.inputType, adminID); err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, `INSERT INTO commerce.product_specification_translations(specification_id,locale,title) VALUES($1::uuid,'fr',$2)`, spec.id, "Spec QA "+marker); err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, `INSERT INTO commerce.product_specification_categories(specification_id,category_id) VALUES($1::uuid,$2::uuid)`, spec.id, spec.category); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = pool.Exec(ctx, `INSERT INTO commerce.product_specification_multi_values(id,specification_id,display_order) VALUES($1::uuid,$2::uuid,1)`, multiValueID, multiSpecificationID); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO commerce.product_specification_multi_value_translations(multi_value_id,locale,title) VALUES($1::uuid,'fr',$2)`, multiValueID, "Valeur QA "+marker); err != nil {
		t.Fatal(err)
	}

	defer func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.sales WHERE seller_account_id=ANY($1::uuid[])`, []string{sellerID, adminID})
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.order_items WHERE seller_account_id=ANY($1::uuid[])`, []string{sellerID, adminID})
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.orders WHERE account_id=$1::uuid`, buyerID)
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.products WHERE creator_account_id=ANY($1::uuid[])`, []string{sellerID, adminID})
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.product_specification_categories WHERE category_id=ANY($1::uuid[])`, []string{categoryID, otherCategoryID})
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.product_specifications WHERE id=ANY($1::uuid[])`, []string{specificationID, foreignSpecificationID, multiSpecificationID})
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.product_filters WHERE id=ANY($1::uuid[])`, []string{filterID, foreignFilterID})
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.product_categories WHERE id=ANY($1::uuid[])`, []string{categoryID, otherCategoryID})
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.outbox_events WHERE aggregate_type IN ('store_product','store_category','store_filter')`)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.audit_events WHERE actor_public_id=$1::uuid`, adminID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.idempotency_keys WHERE owner_public_id=$1::uuid`, adminID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.account_roles WHERE role_id=$1::uuid`, staffRoleID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.roles WHERE id=$1::uuid`, staffRoleID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, []string{adminID, sellerID, buyerID})
	}()

	repository := NewPostgresRepository(pool)
	percent := 1500

	// Création : le produit naît en attente, sans catégorie ni prix.
	created, err := repository.Create(ctx, CreateCommand{ActorID: adminID, IdempotencyKey: uuid.NewString(), Input: CreateInput{
		CreatorID: sellerID, ProductType: "physical", Slug: "qa-produit-" + marker, Locale: "fr",
		Title: "Produit QA " + marker, Summary: "Résumé QA", Description: "Description QA", SEODescription: "SEO QA",
		Commission: Commission{Kind: "percent", BasisPoints: &percent},
	}})
	if err != nil {
		t.Fatal(err)
	}
	productID := created.Product.PublicID
	if created.Product.Status != "pending" || created.Product.CategoryID != nil || created.Product.PriceMinor != 0 || created.Product.Version != 1 {
		t.Fatalf("a new product is pending and bare: %#v", created.Product)
	}
	if created.Product.LegacyID != nil {
		t.Fatalf("a natively created product carries no legacy id: %#v", created.Product.LegacyID)
	}

	// Le slug est unique.
	if _, err = repository.Create(ctx, CreateCommand{ActorID: adminID, IdempotencyKey: uuid.NewString(), Input: CreateInput{
		CreatorID: sellerID, ProductType: "virtual", Slug: "qa-produit-" + marker, Locale: "fr",
		Title: "Doublon QA", Summary: "x", Description: "y", Commission: Commission{Kind: "percent"},
	}}); !errors.Is(err, ErrSlugTaken) {
		t.Fatalf("a duplicate slug must be refused, got %v", err)
	}

	// Une commission ne peut pas être à la fois un pourcentage et un montant.
	fixed := int64(500)
	if _, err = repository.Create(ctx, CreateCommand{ActorID: adminID, IdempotencyKey: uuid.NewString(), Input: CreateInput{
		CreatorID: sellerID, ProductType: "virtual", Slug: "qa-mixte-" + marker, Locale: "fr",
		Title: "Mixte QA", Summary: "x", Description: "y",
		Commission: Commission{Kind: "percent", BasisPoints: &percent, FixedMinor: &fixed},
	}}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("a commission cannot be both a percent and an amount, got %v", err)
	}

	// Approuver une fiche incomplète est refusé : Laravel approuvait tout.
	if _, err = repository.Moderate(ctx, ModerateCommand{ActorID: adminID, ProductID: productID, IdempotencyKey: uuid.NewString(),
		ExpectedVersion: 1, Status: "active"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("an incomplete product must not be published, got %v", err)
	}

	price, inventory, warning, deliveryFee, deliveryDays := int64(12_345), 10, 2, int64(500), 3
	fullInput := UpdateInput{
		CreatorID: sellerID, CategoryID: categoryID, ProductType: "physical", Slug: "qa-produit-" + marker,
		Status: "pending", Locale: "fr", Title: "Produit QA " + marker, Summary: "Résumé QA", Description: "Description QA",
		SEODescription: "SEO QA", PriceMinor: &price, Commission: Commission{Kind: "percent", BasisPoints: &percent},
		DeliveryFeeMinor: &deliveryFee, DeliveryDays: &deliveryDays,
		Inventory: &inventory, InventoryWarning: &warning, MessageForReviewer: "Merci de vérifier la notice.",
		Thumbnail: "store/qa/thumb.jpg", Images: []string{"store/qa/1.jpg", "store/qa/2.jpg"},
		VideoDemo: "store/qa/demo.mp4", FilterOptionIDs: []string{optionID},
		Specifications: []SpecificationInput{
			{SpecificationID: specificationID, Value: "20 cm"},
			{SpecificationID: multiSpecificationID, MultiValueIDs: []string{multiValueID}},
		},
	}

	// Une option de filtre étrangère à la catégorie est refusée.
	foreign := fullInput
	foreign.FilterOptionIDs = []string{foreignOptionID}
	if _, err = repository.Update(ctx, UpdateCommand{ActorID: adminID, ProductID: productID, IdempotencyKey: uuid.NewString(),
		ExpectedVersion: 1, Input: foreign}); !errors.Is(err, ErrInvalidFilterOption) {
		t.Fatalf("a foreign filter option must be refused, got %v", err)
	}

	// Une spécification étrangère aussi.
	foreignSpec := fullInput
	foreignSpec.Specifications = []SpecificationInput{{SpecificationID: foreignSpecificationID, Value: "x"}}
	if _, err = repository.Update(ctx, UpdateCommand{ActorID: adminID, ProductID: productID, IdempotencyKey: uuid.NewString(),
		ExpectedVersion: 1, Input: foreignSpec}); !errors.Is(err, ErrInvalidSpecification) {
		t.Fatalf("a foreign specification must be refused, got %v", err)
	}

	// Une spécification à valeurs multiples sans valeur est refusée.
	emptyMulti := fullInput
	emptyMulti.Specifications = []SpecificationInput{{SpecificationID: multiSpecificationID}}
	if _, err = repository.Update(ctx, UpdateCommand{ActorID: adminID, ProductID: productID, IdempotencyKey: uuid.NewString(),
		ExpectedVersion: 1, Input: emptyMulti}); !errors.Is(err, ErrInvalidSpecification) {
		t.Fatalf("a multi-value specification needs at least one value, got %v", err)
	}

	// Une fiche sans vignette ou sans image est refusée, comme dans la source.
	noThumb := fullInput
	noThumb.Thumbnail = ""
	if _, err = repository.Update(ctx, UpdateCommand{ActorID: adminID, ProductID: productID, IdempotencyKey: uuid.NewString(),
		ExpectedVersion: 1, Input: noThumb}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("a product without a thumbnail must be refused, got %v", err)
	}

	// La fiche complète passe.
	updated, err := repository.Update(ctx, UpdateCommand{ActorID: adminID, ProductID: productID, IdempotencyKey: uuid.NewString(),
		ExpectedVersion: 1, Input: fullInput})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Product.Version != 2 || updated.Product.CategoryID == nil || *updated.Product.CategoryID != categoryID {
		t.Fatalf("unexpected updated product: %#v", updated.Product)
	}
	if updated.Product.PriceMinor != 12_345 {
		t.Fatalf("the price must stay an integer in minor units: %d", updated.Product.PriceMinor)
	}
	if updated.Product.InventoryUpdatedAt == nil {
		t.Fatal("changing the inventory must date it")
	}
	if updated.Product.RemainingInventory == nil || *updated.Product.RemainingInventory != 10 {
		t.Fatalf("unexpected remaining inventory: %#v", updated.Product.RemainingInventory)
	}

	detail, err := repository.Find(ctx, productID, "fr")
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Translations) != 1 || detail.Translations[0].Title != "Produit QA "+marker {
		t.Fatalf("unexpected translations: %#v", detail.Translations)
	}
	if detail.MessageForReviewer != "Merci de vérifier la notice." {
		t.Fatalf("the reviewer message must be kept: %q", detail.MessageForReviewer)
	}
	var thumbnails, images, videos int
	for _, media := range detail.Media {
		switch media.Kind {
		case "thumbnail":
			thumbnails++
		case "image":
			images++
		case "video":
			videos++
		}
	}
	if thumbnails != 1 || images != 2 || videos != 1 {
		t.Fatalf("unexpected media: %d thumbnails, %d images, %d videos", thumbnails, images, videos)
	}
	if len(detail.FilterOptionIDs) != 1 || detail.FilterOptionIDs[0] != optionID {
		t.Fatalf("unexpected filter options: %#v", detail.FilterOptionIDs)
	}
	if len(detail.SelectedSpecifications) != 2 {
		t.Fatalf("unexpected specifications: %#v", detail.SelectedSpecifications)
	}

	// Réenregistrer la même fiche ne redate pas l'inventaire inchangé.
	stamp := *updated.Product.InventoryUpdatedAt
	again, err := repository.Update(ctx, UpdateCommand{ActorID: adminID, ProductID: productID, IdempotencyKey: uuid.NewString(),
		ExpectedVersion: 2, Input: fullInput})
	if err != nil {
		t.Fatal(err)
	}
	if again.Product.InventoryUpdatedAt == nil || !again.Product.InventoryUpdatedAt.Equal(stamp) {
		t.Fatalf("an unchanged inventory must keep its date: %#v", again.Product.InventoryUpdatedAt)
	}

	// Version périmée refusée.
	if _, err = repository.Update(ctx, UpdateCommand{ActorID: adminID, ProductID: productID, IdempotencyKey: uuid.NewString(),
		ExpectedVersion: 1, Input: fullInput}); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("a stale version must be refused, got %v", err)
	}

	// Modération : une seule écriture, versionnée, qui trace son auteur.
	approved, err := repository.Moderate(ctx, ModerateCommand{ActorID: adminID, ProductID: productID, IdempotencyKey: uuid.NewString(),
		ExpectedVersion: 3, Status: "active", Note: "Conforme."})
	if err != nil {
		t.Fatal(err)
	}
	if approved.Product.Status != "active" || approved.Product.PublishedAt == nil || approved.Product.ModeratedBy == nil || *approved.Product.ModeratedBy != adminID {
		t.Fatalf("approval must publish and trace: %#v", approved.Product)
	}
	rejected, err := repository.Moderate(ctx, ModerateCommand{ActorID: adminID, ProductID: productID, IdempotencyKey: uuid.NewString(),
		ExpectedVersion: 4, Status: "inactive", Note: "Non conforme."})
	if err != nil {
		t.Fatal(err)
	}
	if rejected.Product.Status != "inactive" || rejected.Product.ModerationNote != "Non conforme." {
		t.Fatalf("rejection must keep its note: %#v", rejected.Product)
	}
	unpublished, err := repository.Moderate(ctx, ModerateCommand{ActorID: adminID, ProductID: productID, IdempotencyKey: uuid.NewString(),
		ExpectedVersion: 5, Status: "pending"})
	if err != nil {
		t.Fatal(err)
	}
	if unpublished.Product.Status != "pending" {
		t.Fatalf("unpublishing must return the product to pending: %#v", unpublished.Product)
	}
	if _, err = repository.Moderate(ctx, ModerateCommand{ActorID: adminID, ProductID: productID, IdempotencyKey: uuid.NewString(),
		ExpectedVersion: 6, Status: "archived"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("an unknown status must be refused, got %v", err)
	}

	// FAQ : création, rejeu, modification, suppression.
	faqKey := uuid.NewString()
	faq, err := repository.SaveFaq(ctx, FaqCommand{ActorID: adminID, ProductID: productID, IdempotencyKey: faqKey,
		Input: FaqInput{Title: "Livraison ?", Answer: "En trois jours.", Locale: "fr"}})
	if err != nil {
		t.Fatal(err)
	}
	if faq.Faq.Order != 1 || faq.Faq.Title != "Livraison ?" || faq.Faq.Version != 1 {
		t.Fatalf("unexpected faq: %#v", faq.Faq)
	}
	replayedFaq, err := repository.SaveFaq(ctx, FaqCommand{ActorID: adminID, ProductID: productID, IdempotencyKey: faqKey,
		Input: FaqInput{Title: "Livraison ?", Answer: "En trois jours.", Locale: "fr"}})
	if err != nil || !replayedFaq.Reused || replayedFaq.Faq.PublicID != faq.Faq.PublicID {
		t.Fatalf("faq replay must be exact: %#v %v", replayedFaq, err)
	}
	editedFaq, err := repository.SaveFaq(ctx, FaqCommand{ActorID: adminID, ProductID: productID, FaqID: faq.Faq.PublicID,
		IdempotencyKey: uuid.NewString(), ExpectedVersion: 1,
		Input: FaqInput{Order: 1, Title: "Délai de livraison ?", Answer: "Trois jours ouvrés.", Locale: "fr"}})
	if err != nil {
		t.Fatal(err)
	}
	if editedFaq.Faq.Version != 2 || editedFaq.Faq.Title != "Délai de livraison ?" {
		t.Fatalf("unexpected edited faq: %#v", editedFaq.Faq)
	}
	if _, err = repository.SaveFaq(ctx, FaqCommand{ActorID: adminID, ProductID: productID, FaqID: uuid.NewString(),
		IdempotencyKey: uuid.NewString(), ExpectedVersion: 1,
		Input: FaqInput{Title: "x", Answer: "y", Locale: "fr"}}); !errors.Is(err, ErrFaqNotFound) {
		t.Fatalf("an unknown faq must be refused, got %v", err)
	}
	removedFaq, err := repository.DeleteFaq(ctx, FaqCommand{ActorID: adminID, ProductID: productID, FaqID: faq.Faq.PublicID, IdempotencyKey: uuid.NewString()})
	if err != nil || removedFaq.ChildID != faq.Faq.PublicID {
		t.Fatalf("unexpected faq deletion: %#v %v", removedFaq, err)
	}

	// Le tri n'exclut jamais : un produit sans vente reste visible, là où
	// Laravel le masquait par une jointure interne.
	for _, sort := range []string{"sales_desc", "income_asc", "inventory_asc"} {
		page, listErr := repository.List(ctx, Query{Search: marker, Sort: sort, Page: 1, PerPage: 10})
		if listErr != nil {
			t.Fatal(listErr)
		}
		if page.Page.Total != 1 || len(page.Items) != 1 {
			t.Fatalf("sorting by %s must not hide a product without sales: %#v", sort, page.Page)
		}
		if page.Items[0].SalesCount != 0 || page.Items[0].NetIncomeMinor != 0 {
			t.Fatalf("a product without sales counts zero: %#v", page.Items[0])
		}
	}

	// Les produits maison sont ceux du personnel.
	inHouse, err := repository.List(ctx, Query{Search: marker, InHouseOnly: true, Page: 1, PerPage: 10})
	if err != nil || inHouse.Page.Total != 0 {
		t.Fatalf("a product created for a non-staff seller is not in-house: %#v %v", inHouse.Page, err)
	}

	// Les options du formulaire n'offrent que des catégories et des créateurs
	// réels, et la devise courante.
	options, err := repository.FormOptions(ctx, "fr")
	if err != nil {
		t.Fatal(err)
	}
	var sawCategory, sawSeller bool
	for _, category := range options.Categories {
		if category.PublicID == categoryID {
			sawCategory = true
		}
	}
	for _, creator := range options.Creators {
		if creator.PublicID == sellerID && !creator.IsStaff {
			sawSeller = true
		}
	}
	if !sawCategory || !sawSeller || options.Currency == "" {
		t.Fatalf("unexpected form options: %t %t %q", sawCategory, sawSeller, options.Currency)
	}

	filters, err := repository.CategoryFilters(ctx, categoryID, "fr")
	if err != nil || len(filters) != 1 || len(filters[0].Options) != 1 {
		t.Fatalf("unexpected category filters: %#v %v", filters, err)
	}
	specifications, err := repository.CategorySpecifications(ctx, categoryID, "fr")
	if err != nil || len(specifications) != 2 {
		t.Fatalf("unexpected category specifications: %#v %v", specifications, err)
	}

	// Export borné et complet.
	exported, err := repository.Export(ctx, Query{Search: marker})
	if err != nil || len(exported) != 1 {
		t.Fatalf("unexpected export: %d rows, %v", len(exported), err)
	}

	// Un produit vendu est archivé, jamais effacé : la vente le référence.
	orderID, orderItemID := uuid.NewString(), uuid.NewString()
	if _, err = pool.Exec(ctx, `INSERT INTO commerce.orders(id,account_id,status,currency,subtotal_minor,total_minor,cart_fingerprint,expires_at,paid_at)
VALUES($1::uuid,$2::uuid,'paid','EUR',12345,12345,$3,CURRENT_TIMESTAMP+INTERVAL '1 day',CURRENT_TIMESTAMP)`, orderID, buyerID, "qa-product-"+marker); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO commerce.order_items(id,order_id,item_kind,product_id,product_type_snapshot,seller_account_id,title_snapshot,quantity,unit_price_minor,subtotal_minor,total_minor)
VALUES($1::uuid,$2::uuid,'product',$3::uuid,'physical',$4::uuid,'Produit QA',2,12345,24690,24690)`, orderItemID, orderID, productID, sellerID); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO commerce.sales(buyer_account_id,seller_account_id,product_id,product_type_snapshot,item_kind,payment_method,status,currency,amount_minor,discount_minor,tax_minor,commission_minor,total_minor,seller_net_minor,sold_at,order_id,order_item_id)
VALUES($1::uuid,$2::uuid,$3::uuid,'physical','product','offline','active','EUR',24690,0,0,0,24690,24690,CURRENT_TIMESTAMP,$4::uuid,$5::uuid)`,
		buyerID, sellerID, productID, orderID, orderItemID); err != nil {
		t.Fatal(err)
	}
	sold, err := repository.Find(ctx, productID, "fr")
	if err != nil {
		t.Fatal(err)
	}
	if sold.SalesCount != 1 || sold.NetIncomeMinor != 24_690 || sold.SoldQuantity != 2 {
		t.Fatalf("unexpected sales figures: %#v", sold)
	}
	if sold.RemainingInventory == nil || *sold.RemainingInventory != 8 {
		t.Fatalf("remaining inventory must subtract the sold quantity: %#v", sold.RemainingInventory)
	}
	archived, err := repository.Delete(ctx, DeleteCommand{ActorID: adminID, ProductID: productID, IdempotencyKey: uuid.NewString(), ExpectedVersion: sold.Version})
	if err != nil || archived.ProductID != productID {
		t.Fatalf("unexpected deletion: %#v %v", archived, err)
	}
	if _, err = repository.Find(ctx, productID, "fr"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an archived product leaves the administration, got %v", err)
	}
	var stillThere bool
	if err = pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commerce.products WHERE id=$1::uuid AND deleted_at IS NOT NULL AND status='inactive')`, productID).Scan(&stillThere); err != nil {
		t.Fatal(err)
	}
	if !stillThere {
		t.Fatal("a sold product must be archived, never erased")
	}

	// Journal complet, sans donnée personnelle.
	var audits, outbox, leaked int
	if err = pool.QueryRow(ctx, `SELECT
(SELECT count(*)::int FROM platform.audit_events WHERE actor_public_id=$1::uuid AND resource_type='store_product'),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='store_product'),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type='store_product' AND (payload::text ILIKE '%produit qa%' OR payload::text ILIKE '%vendeur%' OR payload::text ILIKE '%livraison%'))`, adminID).
		Scan(&audits, &outbox, &leaked); err != nil {
		t.Fatal(err)
	}
	if audits < 10 || outbox < 10 || leaked != 0 {
		t.Fatalf("unexpected journal: %d audits, %d outbox, %d leaked", audits, outbox, leaked)
	}
}
