package commerce

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestProductCartCreatesInventorySafeImmutableOrder(t *testing.T) {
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
	rows, err := pool.Query(ctx, `SELECT id::text FROM identity.accounts WHERE status='active' AND deleted_at IS NULL ORDER BY legacy_id NULLS LAST LIMIT 3`)
	if err != nil {
		t.Fatal(err)
	}
	accounts := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		accounts = append(accounts, id)
	}
	rows.Close()
	if len(accounts) < 3 {
		pool.Close()
		t.Skip("three active accounts are required")
	}
	sellerID, firstBuyerID, secondBuyerID := accounts[0], accounts[1], accounts[2]
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	categoryID, productID := uuid.NewString(), uuid.NewString()
	keys, orderIDs, cartItemIDs := []string{}, []string{}, []string{}
	newKey := func() string { key := uuid.NewString(); keys = append(keys, key); return key }
	t.Cleanup(func() {
		for _, key := range keys {
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.idempotency_keys WHERE idempotency_key=$1`, key)
		}
		for _, id := range cartItemIDs {
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.audit_events WHERE resource_type='commerce_cart_item' AND resource_public_id=$1`, id)
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE aggregate_type='commerce_cart_item' AND aggregate_id=$1`, id)
		}
		for _, id := range orderIDs {
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.audit_events WHERE resource_type='commerce_order' AND resource_public_id=$1`, id)
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE aggregate_type='commerce_order' AND aggregate_id=$1`, id)
		}
		if len(orderIDs) > 0 {
			_, _ = pool.Exec(context.Background(), `DELETE FROM commerce.inventory_reservations WHERE order_item_id IN (SELECT id FROM commerce.order_items WHERE order_id=ANY($1::uuid[]))`, orderIDs)
			_, _ = pool.Exec(context.Background(), `DELETE FROM commerce.order_shipping_addresses WHERE order_id=ANY($1::uuid[])`, orderIDs)
			_, _ = pool.Exec(context.Background(), `DELETE FROM commerce.order_items WHERE order_id=ANY($1::uuid[])`, orderIDs)
			_, _ = pool.Exec(context.Background(), `DELETE FROM commerce.orders WHERE id=ANY($1::uuid[])`, orderIDs)
		}
		_, _ = pool.Exec(context.Background(), `DELETE FROM commerce.cart_items WHERE product_id=$1::uuid`, productID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM commerce.product_translations WHERE product_id=$1::uuid`, productID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM commerce.products WHERE id=$1::uuid`, productID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM commerce.product_category_translations WHERE category_id=$1::uuid`, categoryID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM commerce.product_categories WHERE id=$1::uuid`, categoryID)
		pool.Close()
	})

	if _, err := pool.Exec(ctx, `INSERT INTO commerce.product_categories(id,slug) VALUES($1::uuid,$2)`, categoryID, "qa-cart-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO commerce.product_category_translations(category_id,locale,title) VALUES($1::uuid,'fr',$2)`, categoryID, "QA "+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO commerce.products(id,creator_account_id,category_id,slug,product_type,status,ordering_enabled,currency,price_minor,unlimited_inventory,inventory,sold_quantity,delivery_fee_minor,tax_basis_points,published_at,created_at,updated_at) VALUES($1::uuid,$2::uuid,$3::uuid,$4,'physical','active',true,'USD',1000,false,3,0,200,1000,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, productID, sellerID, categoryID, "qa-cart-product-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO commerce.product_translations(product_id,locale,title) VALUES($1::uuid,'fr',$2)`, productID, "Produit panier "+suffix); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool, "qa-product-order-private-data-secret-at-least-32-bytes")
	shipping := &ShippingAddressInput{Recipient: "Acheteur QA", Phone: "+243999000111", AddressLine1: "10 avenue des Tests", City: "Goma", Region: "Nord-Kivu", PostalCode: "00000", CountryCode: "CD"}
	addKey := newKey()
	added, err := repository.AddProduct(ctx, firstBuyerID, productID, 2, addKey, "fr")
	if err != nil {
		t.Fatal(err)
	}
	cartItemIDs = append(cartItemIDs, added.ItemPublicID)
	if !added.Created || added.Cart.ItemCount != 2 || len(added.Cart.Items) != 1 || added.Cart.Items[0].Product == nil || added.Cart.Items[0].Course != nil || added.Cart.Items[0].Product.Title != "Produit panier "+suffix {
		t.Fatalf("unexpected product cart %#v", added)
	}
	replayedAdd, err := repository.AddProduct(ctx, firstBuyerID, productID, 2, addKey, "fr")
	if err != nil || replayedAdd.ItemPublicID != added.ItemPublicID {
		t.Fatalf("product add replay %#v %v", replayedAdd, err)
	}
	if _, err := repository.AddProduct(ctx, firstBuyerID, productID, 3, addKey, "fr"); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("changed add payload reused key: %v", err)
	}

	orderKey := newKey()
	createdInput := CheckoutInput{Currency: "USD", ItemKind: "product", ShippingAddress: shipping}
	created, err := repository.CreateOrder(ctx, firstBuyerID, orderKey, createdInput, "fr")
	if err != nil {
		t.Fatal(err)
	}
	orderIDs = append(orderIDs, created.Order.PublicID)
	if created.Order.SubtotalMinor != 2000 || created.Order.TaxMinor != 200 || created.Order.ShippingMinor != 200 || created.Order.TotalMinor != 2400 || len(created.Order.Items) != 1 || created.Order.Items[0].ProductPublicID != productID || created.Order.Items[0].ProductType != "physical" {
		t.Fatalf("unexpected product order %#v", created.Order)
	}
	if created.Order.CanPay || len(created.Order.PaymentMethods) != 0 || !created.Order.ShippingAddressConfigured {
		t.Fatalf("product order payment/address state %#v", created.Order)
	}
	replayedOrder, err := repository.CreateOrder(ctx, firstBuyerID, orderKey, createdInput, "fr")
	if err != nil || replayedOrder.Order.PublicID != created.Order.PublicID {
		t.Fatalf("product order replay %#v %v", replayedOrder, err)
	}
	var reservations int
	if err := pool.QueryRow(ctx, `SELECT COALESCE(sum(quantity),0)::int FROM commerce.inventory_reservations WHERE product_id=$1::uuid AND status='active'`, productID).Scan(&reservations); err != nil || reservations != 2 {
		t.Fatalf("reserved inventory=%d err=%v", reservations, err)
	}

	if _, err := repository.AddProduct(ctx, secondBuyerID, productID, 2, newKey(), "fr"); !errors.Is(err, ErrProductInventory) {
		t.Fatalf("oversold reserved inventory: %v", err)
	}
	second, err := repository.AddProduct(ctx, secondBuyerID, productID, 1, newKey(), "fr")
	if err != nil {
		t.Fatal(err)
	}
	cartItemIDs = append(cartItemIDs, second.ItemPublicID)
	secondShipping := &ShippingAddressInput{Recipient: "Deuxième acheteur", Phone: "+243999000222", AddressLine1: "20 avenue des Tests", City: "Bukavu", CountryCode: "CD"}
	secondOrder, err := repository.CreateOrder(ctx, secondBuyerID, newKey(), CheckoutInput{Currency: "USD", ItemKind: "product", ShippingAddress: secondShipping}, "fr")
	if err != nil {
		t.Fatal(err)
	}
	orderIDs = append(orderIDs, secondOrder.Order.PublicID)
	if err := pool.QueryRow(ctx, `SELECT COALESCE(sum(quantity),0)::int FROM commerce.inventory_reservations WHERE product_id=$1::uuid AND status='active'`, productID).Scan(&reservations); err != nil || reservations != 3 {
		t.Fatalf("full reservation=%d err=%v", reservations, err)
	}

	if _, err := pool.Exec(ctx, `UPDATE commerce.products SET price_minor=1500,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, productID); err != nil {
		t.Fatal(err)
	}
	immutable, err := repository.GetOrder(ctx, firstBuyerID, created.Order.PublicID, "fr")
	if err != nil || immutable.Items[0].UnitPriceMinor != 1000 || immutable.TotalMinor != 2400 {
		t.Fatalf("product order snapshot changed %#v %v", immutable, err)
	}
	if _, err := repository.GetOrder(ctx, secondBuyerID, created.Order.PublicID, "fr"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("product order ownership isolation failed: %v", err)
	}
	if _, err := repository.SubmitOfflinePayment(ctx, firstBuyerID, created.Order.PublicID, newKey(), OfflinePaymentSubmit{PaymentAccountID: uuid.NewString(), ReferenceNumber: "QA-" + suffix, PaidAt: time.Now().UTC().Format(time.RFC3339Nano)}, "fr"); !errors.Is(err, ErrPaymentUnavailable) {
		t.Fatalf("product order accepted unsupported payment: %v", err)
	}
}
