package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresRepositoryEnforcesPublicProductVisibility(t *testing.T) {
	databaseURL := os.Getenv("LMS_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("LMS_TEST_POSTGRES_URL is not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	var sellerID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM identity.accounts WHERE status='active' ORDER BY legacy_id NULLS LAST LIMIT 1`).Scan(&sellerID); err != nil {
		t.Fatal(err)
	}
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	legacy := -time.Now().UnixNano()
	var categoryID string
	if err := pool.QueryRow(ctx, `INSERT INTO commerce.product_categories(id,legacy_id,slug,display_order) VALUES(gen_random_uuid(),$1,$2,1) RETURNING id::text`, legacy, "qa-books-"+suffix).Scan(&categoryID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO commerce.product_category_translations(legacy_id,category_id,locale,title) VALUES($1,$2::uuid,'fr',$3)`, legacy, categoryID, "Guides QA "+suffix); err != nil {
		t.Fatal(err)
	}
	type fixture struct {
		id, slug, status string
		ordering         bool
	}
	fixtures := []fixture{{slug: "qa-public-product-" + suffix, status: "active", ordering: true}, {slug: "qa-inactive-product-" + suffix, status: "inactive", ordering: true}, {slug: "qa-unordered-product-" + suffix, status: "active", ordering: false}}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM commerce.products WHERE category_id=$1::uuid`, categoryID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM commerce.product_categories WHERE id=$1::uuid`, categoryID)
		pool.Close()
	})
	for index := range fixtures {
		item := &fixtures[index]
		if err := pool.QueryRow(ctx, `INSERT INTO commerce.products(id,legacy_id,creator_account_id,category_id,slug,product_type,status,ordering_enabled,currency,price_minor,unlimited_inventory,published_at,created_at,updated_at) VALUES(gen_random_uuid(),$1,$2::uuid,$3::uuid,$4,'virtual',$5,$6,'USD',2500,true,CASE WHEN $5='active' THEN CURRENT_TIMESTAMP ELSE NULL END,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP) RETURNING id::text`, legacy-int64(index+1), sellerID, categoryID, item.slug, item.status, item.ordering).Scan(&item.id); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO commerce.product_translations(legacy_id,product_id,locale,title,summary) VALUES($1,$2::uuid,'fr',$3,'Preuve catalogue')`, legacy-int64(index+10), item.id, "Python QA "+suffix); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO commerce.product_media(id,legacy_id,product_id,media_type,path,display_order) VALUES(gen_random_uuid(),$1,$2::uuid,'thumbnail','/assets/admin/img/products/product-1.jpg',1),(gen_random_uuid(),$3,$2::uuid,'image','/assets/admin/img/products/product-2.jpg',2)`, legacy-20, fixtures[0].id, legacy-21); err != nil {
		t.Fatal(err)
	}
	repository := NewPostgresRepository(pool)
	page, err := repository.List(ctx, CatalogQuery{Search: suffix, Category: "qa-books-" + suffix, ProductType: "virtual", Pricing: "paid", Availability: "in_stock", Locale: "fr", PerPage: 12})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Page.Total != 1 || page.Items[0].Slug != fixtures[0].slug || !page.Items[0].InStock || page.Items[0].Category == nil {
		t.Fatalf("public page=%#v", page)
	}
	detail, err := repository.FindPublic(ctx, fixtures[0].slug, "fr")
	if err != nil || len(detail.Media) != 2 || detail.Thumbnail == "" || detail.Seller.DisplayName == "" {
		t.Fatalf("detail=%#v err=%v", detail, err)
	}
	for _, hidden := range fixtures[1:] {
		if _, err := repository.FindPublic(ctx, hidden.slug, "fr"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("hidden product %s returned %v", hidden.slug, err)
		}
	}
	categories, err := repository.Categories(ctx, "fr")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, category := range categories {
		if category.PublicID == categoryID && category.ProductCount == 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("category count missing: %#v", categories)
	}
}
