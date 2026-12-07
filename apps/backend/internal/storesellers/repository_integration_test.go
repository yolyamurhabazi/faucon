package storesellers

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestStoreSellerListingAggregatesProductsAndNetSales(t *testing.T) {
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
	sellerID, buyerID, outsiderID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	categoryID := uuid.NewString()
	virtualProduct, physicalProduct := uuid.NewString(), uuid.NewString()
	roleID, groupID := uuid.NewString(), uuid.NewString()
	legacyBase := -uuid.New().ID()

	accounts := []struct {
		id, name string
	}{
		{sellerID, "Vendeur QA " + marker},
		{buyerID, "Acheteur QA " + marker},
		{outsiderID, "Sans produit QA " + marker},
	}
	for _, account := range accounts {
		if _, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,$3,'active',true)`, account.id, "store-seller-"+account.id[:8]+"-"+marker+"@example.test", account.name); err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, `INSERT INTO identity.account_credentials(account_id,auth_version) VALUES($1::uuid,1)`, account.id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = pool.Exec(ctx, `INSERT INTO identity.roles(id,legacy_id,code,is_administrator) VALUES($1::uuid,$2,$3,false)`, roleID, int64(legacyBase), "qa_seller_"+marker); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO identity.account_roles(account_id,role_id,is_primary) VALUES($1::uuid,$2::uuid,false)`, sellerID, roleID); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO identity.account_groups(id,legacy_id,creator_account_id,name,status) VALUES($1::uuid,$2,$3::uuid,$4,'active')`, groupID, int64(legacyBase)-1, sellerID, "Groupe QA "+marker); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO identity.account_group_members(group_id,account_id) VALUES($1::uuid,$2::uuid)`, groupID, sellerID); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO commerce.product_categories(id,slug,enabled,display_order,icon,created_by) VALUES($1::uuid,$2,true,1,'shopping-bag',$3::uuid)`, categoryID, "qa-seller-category-"+marker, sellerID); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO commerce.product_category_translations(category_id,locale,title,subtitle) VALUES($1::uuid,'fr',$2,'Sous-titre QA')`, categoryID, "Rayon vendeurs QA "+marker); err != nil {
		t.Fatal(err)
	}
	products := []struct {
		id, kind, status string
	}{
		{virtualProduct, "virtual", "active"},
		{physicalProduct, "physical", "draft"},
	}
	for index, product := range products {
		published := "CURRENT_TIMESTAMP"
		if product.status != "active" {
			published = "NULL"
		}
		if _, err = pool.Exec(ctx, `INSERT INTO commerce.products(id,creator_account_id,category_id,slug,product_type,status,currency,unlimited_inventory,published_at,created_at,updated_at) VALUES($1::uuid,$2::uuid,$3::uuid,$4,$5,$6,'EUR',true,`+published+`,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`,
			product.id, sellerID, categoryID, "qa-seller-product-"+marker+"-"+string(rune('a'+index)), product.kind, product.status); err != nil {
			t.Fatal(err)
		}
	}

	defer func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.sales WHERE seller_account_id=$1::uuid`, sellerID)
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.products WHERE creator_account_id=$1::uuid`, sellerID)
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.product_categories WHERE id=$1::uuid`, categoryID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.account_group_members WHERE group_id=$1::uuid`, groupID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.account_groups WHERE id=$1::uuid`, groupID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.account_roles WHERE role_id=$1::uuid`, roleID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.roles WHERE id=$1::uuid`, roleID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, []string{sellerID, buyerID, outsiderID})
	}()

	// Deux ventes actives et une remboursée : seules les actives comptent.
	sales := []struct {
		product, snapshot, status string
		net                       int64
	}{
		{virtualProduct, "virtual", "active", 1500},
		{physicalProduct, "physical", "active", 2500},
		{virtualProduct, "virtual", "refunded", 900},
	}
	for _, sale := range sales {
		refunded := "NULL"
		if sale.status == "refunded" {
			refunded = "CURRENT_TIMESTAMP"
		}
		if _, err = pool.Exec(ctx, `INSERT INTO commerce.sales(buyer_account_id,seller_account_id,product_id,product_type_snapshot,item_kind,payment_method,status,currency,amount_minor,discount_minor,tax_minor,commission_minor,total_minor,seller_net_minor,sold_at,refunded_at)
VALUES($1::uuid,$2::uuid,$3::uuid,$4,'product','offline',$5,'EUR',$6,0,0,0,$6,$6,CURRENT_TIMESTAMP,`+refunded+`)`,
			buyerID, sellerID, sale.product, sale.snapshot, sale.status, sale.net); err != nil {
			t.Fatal(err)
		}
	}

	repository := NewPostgresRepository(pool)
	page, err := repository.List(ctx, Query{Search: "Vendeur QA " + marker, Page: 1, PerPage: 12})
	if err != nil {
		t.Fatal(err)
	}
	if page.Page.Total != 1 || len(page.Items) != 1 {
		t.Fatalf("unexpected seller page: %#v", page.Page)
	}
	seller := page.Items[0]
	if seller.PublicID != sellerID || seller.DisplayName != "Vendeur QA "+marker {
		t.Fatalf("unexpected seller identity: %#v", seller)
	}
	if seller.ProductsTotal != 2 || seller.VirtualProducts != 1 || seller.PhysicalProducts != 1 || seller.PublishedProducts != 1 {
		t.Fatalf("unexpected product counts: %#v", seller)
	}
	if seller.NetSalesMinor != 4000 || seller.VirtualSalesMinor != 1500 || seller.PhysicalSalesMinor != 2500 {
		t.Fatalf("net sales must exclude refunds: %#v", seller)
	}
	if seller.RefundedSalesMinor != 900 || seller.SalesCount != 2 {
		t.Fatalf("unexpected refund figures: %#v", seller)
	}
	if seller.Currency != "EUR" || seller.LastSaleAt == nil || seller.FirstProductAt == nil {
		t.Fatalf("unexpected currency or dates: %#v", seller)
	}
	if len(seller.Roles) != 1 || seller.Roles[0] != "qa_seller_"+marker {
		t.Fatalf("unexpected roles: %#v", seller.Roles)
	}
	if len(seller.Groups) != 1 || seller.Groups[0] != "Groupe QA "+marker {
		t.Fatalf("unexpected groups: %#v", seller.Groups)
	}

	// Un compte sans produit n'est jamais un vendeur.
	outsider, err := repository.List(ctx, Query{Search: "Sans produit QA " + marker, Page: 1, PerPage: 12})
	if err != nil || outsider.Page.Total != 0 {
		t.Fatalf("an account without product must not be listed: %#v %v", outsider.Page, err)
	}

	// Les filtres de rôle et de groupe retiennent, puis excluent.
	byRole, err := repository.List(ctx, Query{Search: marker, Role: "qa_seller_" + marker, Page: 1, PerPage: 12})
	if err != nil || byRole.Page.Total != 1 {
		t.Fatalf("role filter is wrong: %#v %v", byRole.Page, err)
	}
	byMissingRole, err := repository.List(ctx, Query{Search: marker, Role: "qa_absent_" + marker, Page: 1, PerPage: 12})
	if err != nil || byMissingRole.Page.Total != 0 {
		t.Fatalf("unknown role must exclude: %#v %v", byMissingRole.Page, err)
	}
	byGroup, err := repository.List(ctx, Query{Search: marker, Group: groupID, Page: 1, PerPage: 12})
	if err != nil || byGroup.Page.Total != 1 {
		t.Fatalf("group filter is wrong: %#v %v", byGroup.Page, err)
	}
	byMissingGroup, err := repository.List(ctx, Query{Search: marker, Group: uuid.NewString(), Page: 1, PerPage: 12})
	if err != nil || byMissingGroup.Page.Total != 0 {
		t.Fatalf("unknown group must exclude: %#v %v", byMissingGroup.Page, err)
	}

	// La synthèse porte sur la boutique entière.
	if page.Summary.Sellers < 1 || page.Summary.Products < 2 || page.Summary.NetSalesMinor < 4000 || page.Summary.RefundedSalesMinor < 900 {
		t.Fatalf("unexpected summary: %#v", page.Summary)
	}

	filters, err := repository.Filters(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var sawRole, sawGroup bool
	for _, option := range filters.Roles {
		if option.Code == "qa_seller_"+marker && option.Sellers >= 1 {
			sawRole = true
		}
	}
	for _, option := range filters.Groups {
		if option.PublicID == groupID && option.Label == "Groupe QA "+marker {
			sawGroup = true
		}
	}
	if !sawRole || !sawGroup {
		t.Fatalf("filter options must only offer what a seller carries: %t %t", sawRole, sawGroup)
	}
}
