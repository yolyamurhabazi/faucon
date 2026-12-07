package commerce

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestProductPaymentCaptureAndRefundAreAtomic(t *testing.T) {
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
	t.Cleanup(pool.Close)

	suffix := fmt.Sprint(time.Now().UnixNano())
	adminID, sellerID, buyerID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	categoryID, physicalID, virtualID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	actors := []string{adminID, sellerID, buyerID}
	var orderID, paymentID, paymentAccountID, taxRuleID string
	keys := []string{}
	newKey := func() string { value := uuid.NewString(); keys = append(keys, value); return value }

	t.Cleanup(func() {
		cleanup := context.Background()
		execCleanup := func(label, query string, args ...any) {
			if _, cleanupErr := pool.Exec(cleanup, query, args...); cleanupErr != nil {
				t.Errorf("cleanup %s: %v", label, cleanupErr)
			}
		}
		if orderID != "" {
			ledgerTx, beginErr := pool.Begin(cleanup)
			if beginErr != nil {
				t.Errorf("begin financial cleanup: %v", beginErr)
			} else {
				ledgerCleanupSteps := []struct {
					label string
					query string
					args  []any
				}{
					{label: "enable ledger maintenance", query: `SET LOCAL lms.allow_ledger_maintenance='true'`},
					{label: "outbox events", query: `DELETE FROM platform.outbox_events WHERE
 (aggregate_type='commerce_order' AND aggregate_id=$1)
 OR (aggregate_type='commerce_ledger_transaction' AND aggregate_id IN (SELECT id::text FROM commerce.ledger_transactions WHERE (source_type='commerce_order' AND source_id=$1::uuid) OR safe_metadata->>'order_public_id'=$1::text))
 OR (aggregate_type='commerce_order_fulfillment' AND aggregate_id IN (SELECT fulfillment.id::text FROM commerce.order_fulfillments fulfillment JOIN commerce.order_items item ON item.id=fulfillment.order_item_id WHERE item.order_id=$1::uuid))
				 OR (aggregate_type='commerce_refund' AND aggregate_id IN (SELECT id::text FROM commerce.refunds WHERE order_id=$1::uuid))
				 OR (aggregate_type='commerce_tax_document' AND payload->>'order_public_id'=$1::text)`, args: []any{orderID}},
					{label: "sales", query: `DELETE FROM commerce.sales WHERE order_id=$1::uuid`, args: []any{orderID}},
					{label: "ledger entries", query: `DELETE FROM commerce.ledger_entries WHERE transaction_id IN (SELECT id FROM commerce.ledger_transactions WHERE (source_type='commerce_order' AND source_id=$1::uuid) OR safe_metadata->>'order_public_id'=$1::text)`, args: []any{orderID}},
					{label: "refunds", query: `DELETE FROM commerce.refunds WHERE order_id=$1::uuid`, args: []any{orderID}},
					{label: "ledger transactions", query: `DELETE FROM commerce.ledger_transactions WHERE (source_type='commerce_order' AND source_id=$1::uuid) OR safe_metadata->>'order_public_id'=$1::text`, args: []any{orderID}},
					{label: "ledger accounts", query: `DELETE FROM commerce.ledger_accounts account WHERE NOT EXISTS(SELECT 1 FROM commerce.ledger_entries entry WHERE entry.ledger_account_id=account.id) AND account.owner_account_id=ANY($1::uuid[])`, args: []any{actors}},
				}
				ledgerCleanupFailed := false
				for _, step := range ledgerCleanupSteps {
					if _, cleanupErr := ledgerTx.Exec(cleanup, step.query, step.args...); cleanupErr != nil {
						t.Errorf("cleanup %s: %v", step.label, cleanupErr)
						ledgerCleanupFailed = true
						break
					}
				}
				if ledgerCleanupFailed {
					_ = ledgerTx.Rollback(cleanup)
				} else if commitErr := ledgerTx.Commit(cleanup); commitErr != nil {
					t.Errorf("commit financial cleanup: %v", commitErr)
				}
			}
			execCleanup("product entitlements", `DELETE FROM commerce.product_entitlements WHERE order_item_id IN (SELECT id FROM commerce.order_items WHERE order_id=$1::uuid)`, orderID)
			execCleanup("order fulfillments", `DELETE FROM commerce.order_fulfillments WHERE order_item_id IN (SELECT id FROM commerce.order_items WHERE order_id=$1::uuid)`, orderID)
			execCleanup("inventory reservations", `DELETE FROM commerce.inventory_reservations WHERE order_item_id IN (SELECT id FROM commerce.order_items WHERE order_id=$1::uuid)`, orderID)
			execCleanup("offline payment request", `DELETE FROM commerce.offline_payment_requests WHERE order_id=$1::uuid`, orderID)
			execCleanup("payment attempts", `DELETE FROM commerce.payment_attempts WHERE order_id=$1::uuid`, orderID)
			execCleanup("shipping address", `DELETE FROM commerce.order_shipping_addresses WHERE order_id=$1::uuid`, orderID)
			execCleanup("order items", `DELETE FROM commerce.order_items WHERE order_id=$1::uuid`, orderID)
			execCleanup("order", `DELETE FROM commerce.orders WHERE id=$1::uuid`, orderID)
		}
		if taxRuleID != "" {
			execCleanup("tax rule outbox events", `DELETE FROM platform.outbox_events WHERE aggregate_type='commerce_tax_rule' AND aggregate_id=$1`, taxRuleID)
			execCleanup("tax rule", `DELETE FROM commerce.tax_rules WHERE id=$1::uuid`, taxRuleID)
		}
		execCleanup("audit events", `DELETE FROM platform.audit_events WHERE actor_public_id=ANY($1::uuid[])`, actors)
		execCleanup("offline payment outbox events", `DELETE FROM platform.outbox_events WHERE aggregate_type IN ('offline_payment_request','offline_payment_account') AND (aggregate_id=$1 OR aggregate_id=$2)`, paymentID, paymentAccountID)
		execCleanup("idempotency keys", `DELETE FROM platform.idempotency_keys WHERE idempotency_key=ANY($1::text[])`, keys)
		execCleanup("cart items", `DELETE FROM commerce.cart_items WHERE product_id=ANY($1::uuid[])`, []string{physicalID, virtualID})
		execCleanup("product translations", `DELETE FROM commerce.product_translations WHERE product_id=ANY($1::uuid[])`, []string{physicalID, virtualID})
		execCleanup("products", `DELETE FROM commerce.products WHERE id=ANY($1::uuid[])`, []string{physicalID, virtualID})
		execCleanup("product category translations", `DELETE FROM commerce.product_category_translations WHERE category_id=$1::uuid`, categoryID)
		execCleanup("product category", `DELETE FROM commerce.product_categories WHERE id=$1::uuid`, categoryID)
		if paymentAccountID != "" {
			execCleanup("offline payment account translations", `DELETE FROM commerce.offline_payment_account_translations WHERE account_id=$1::uuid`, paymentAccountID)
			execCleanup("offline payment account", `DELETE FROM commerce.offline_payment_accounts WHERE id=$1::uuid`, paymentAccountID)
		}
		execCleanup("accounts", `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, actors)
	})

	if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
($1::uuid,$2,'Admin produits QA','active',true),($3::uuid,$4,'Vendeur produits QA','active',true),($5::uuid,$6,'Acheteur produits QA','active',true)`,
		adminID, "product-admin-"+suffix+"@example.test", sellerID, "product-seller-"+suffix+"@example.test", buyerID, "product-buyer-"+suffix+"@example.test"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO commerce.product_categories(id,slug) VALUES($1::uuid,$2)`, categoryID, "qa-paid-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO commerce.product_category_translations(category_id,locale,title) VALUES($1::uuid,'fr','Produits QA')`, categoryID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO commerce.products(id,creator_account_id,category_id,slug,product_type,status,ordering_enabled,currency,price_minor,unlimited_inventory,inventory,sold_quantity,delivery_fee_minor,tax_basis_points,commission_basis_points,published_at,created_at,updated_at) VALUES
($1::uuid,$3::uuid,$4::uuid,$5,'physical','active',true,'USD',1000,false,5,0,200,1000,500,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),
($2::uuid,$3::uuid,$4::uuid,$6,'virtual','active',true,'USD',500,true,NULL,0,NULL,0,1000,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, physicalID, virtualID, sellerID, categoryID, "qa-physical-"+suffix, "qa-virtual-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO commerce.product_translations(product_id,locale,title) VALUES($1::uuid,'fr','Produit physique QA'),($2::uuid,'fr','Produit numérique QA')`, physicalID, virtualID); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool, "qa-product-payment-private-data-secret-at-least-32-bytes")
	taxSummaryStart := time.Now().UTC().Add(-24 * time.Hour).Format(time.RFC3339Nano)
	taxSummaryEnd := time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339Nano)
	baselineTaxSummary, err := repository.GetTaxSummary(ctx, "USD", taxSummaryStart, taxSummaryEnd)
	if err != nil {
		t.Fatal(err)
	}
	taxRuleInput := TaxRuleInput{
		CountryCode:     "CD",
		TaxClass:        "physical_product",
		Name:            "TVA produits QA",
		RateBasisPoints: 1200,
		Status:          "active",
		ValidFrom:       time.Now().UTC().Add(-time.Hour).Format(time.RFC3339Nano),
	}
	taxRuleKey := newKey()
	taxRule, err := repository.CreateTaxRule(ctx, adminID, taxRuleKey, taxRuleInput)
	if err != nil || taxRule.RateBasisPoints != 1200 || taxRule.CountryCode != "CD" {
		t.Fatalf("tax rule=%#v err=%v", taxRule, err)
	}
	taxRuleID = taxRule.PublicID
	replayedTaxRule, err := repository.CreateTaxRule(ctx, adminID, taxRuleKey, taxRuleInput)
	if err != nil || replayedTaxRule.PublicID != taxRuleID {
		t.Fatalf("idempotent tax rule=%#v err=%v", replayedTaxRule, err)
	}
	if _, err := repository.CreateTaxRule(ctx, adminID, newKey(), TaxRuleInput{
		CountryCode:     "CD",
		TaxClass:        "physical_product",
		Name:            "TVA concurrente QA",
		RateBasisPoints: 1500,
		Status:          "active",
		ValidFrom:       time.Now().UTC().Add(-30 * time.Minute).Format(time.RFC3339Nano),
	}); err != ErrTaxRuleConflict {
		t.Fatalf("overlapping active tax rule accepted: %v", err)
	}
	taxRules, err := repository.ListTaxRules(ctx, TaxRuleQuery{CountryCode: "CD", TaxClass: "physical_product", Status: "active", Page: 1, PerPage: 20})
	if err != nil || taxRules.Total < 1 {
		t.Fatalf("tax rules=%#v err=%v", taxRules, err)
	}
	account, err := repository.CreateOfflinePaymentAccount(ctx, adminID, newKey(), OfflinePaymentAccountCreate{Locale: "fr", Title: "Banque produits QA", Currency: "USD", AccountDetails: map[string]string{"Compte": "QA-PRODUCTS"}})
	if err != nil {
		t.Fatal(err)
	}
	paymentAccountID = account.PublicID
	if _, err := repository.AddProduct(ctx, buyerID, physicalID, 2, newKey(), "fr"); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.AddProduct(ctx, buyerID, virtualID, 1, newKey(), "fr"); err != nil {
		t.Fatal(err)
	}
	address := &ShippingAddressInput{Recipient: "Acheteur produits QA", Phone: "+243999111222", AddressLine1: "15 avenue du Commerce", City: "Goma", Region: "Nord-Kivu", PostalCode: "00000", CountryCode: "CD"}
	checkout, err := repository.CreateOrder(ctx, buyerID, newKey(), CheckoutInput{Currency: "USD", ItemKind: "product", ShippingAddress: address}, "fr")
	if err != nil {
		t.Fatal(err)
	}
	orderID = checkout.Order.PublicID
	if checkout.Order.TotalMinor != 2940 || checkout.Order.TaxMinor != 240 || checkout.Order.TaxCountry != "CD" || checkout.Order.TaxEvidenceSource != "shipping_address" || checkout.Order.ShippingMinor != 200 || !checkout.Order.ShippingAddressConfigured || !checkout.Order.CanPay || len(checkout.Order.PaymentMethods) != 1 {
		t.Fatalf("product checkout=%#v", checkout.Order)
	}
	if len(checkout.Order.Items) != 2 || checkout.Order.Items[0].TaxRateBasisPoints+checkout.Order.Items[1].TaxRateBasisPoints != 1200 {
		t.Fatalf("product tax snapshots=%#v", checkout.Order.Items)
	}
	var plaintextLeak int
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM commerce.order_shipping_addresses WHERE order_id=$1::uuid AND encode(encrypted_payload,'escape') LIKE '%avenue du Commerce%'`, orderID).Scan(&plaintextLeak); err != nil || plaintextLeak != 0 {
		t.Fatal("encrypted address was unexpectedly readable as plaintext")
	}

	submitted, err := repository.SubmitOfflinePayment(ctx, buyerID, orderID, newKey(), OfflinePaymentSubmit{PaymentAccountID: paymentAccountID, ReferenceNumber: "PAY-PRODUCT-" + suffix, PaidAt: time.Now().UTC().Format(time.RFC3339Nano)}, "fr")
	if err != nil || submitted.Status != "processing" || submitted.OfflinePayment == nil {
		t.Fatalf("submitted=%#v err=%v", submitted, err)
	}
	paymentID = submitted.OfflinePayment.PublicID
	var held, cartRows int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*)::int FROM commerce.inventory_reservations WHERE order_item_id IN (SELECT id FROM commerce.order_items WHERE order_id=$1::uuid) AND status='held'),(SELECT count(*)::int FROM commerce.cart_items WHERE account_id=$2::uuid AND product_id IN ($3::uuid,$4::uuid))`, orderID, buyerID, physicalID, virtualID).Scan(&held, &cartRows); err != nil || held != 1 || cartRows != 0 {
		t.Fatalf("payment hold=%d cart=%d err=%v", held, cartRows, err)
	}

	approved, err := repository.ReviewOfflinePayment(ctx, adminID, paymentID, newKey(), OfflinePaymentReview{Decision: "approve"})
	if err != nil || approved.Status != "approved" {
		t.Fatalf("approved=%#v err=%v", approved, err)
	}
	var saleRows, consumed, entitlementRows, availableFulfillments, pendingFulfillments, physicalSold, virtualSold int
	var debit, credit int64
	if err := pool.QueryRow(ctx, `SELECT
 (SELECT count(*)::int FROM commerce.sales WHERE order_id=$1::uuid AND item_kind='product' AND status='active'),
 (SELECT count(*)::int FROM commerce.inventory_reservations WHERE order_item_id IN (SELECT id FROM commerce.order_items WHERE order_id=$1::uuid) AND status='consumed'),
 (SELECT count(*)::int FROM commerce.product_entitlements WHERE order_item_id IN (SELECT id FROM commerce.order_items WHERE order_id=$1::uuid) AND status='active'),
 (SELECT count(*)::int FROM commerce.order_fulfillments WHERE order_item_id IN (SELECT id FROM commerce.order_items WHERE order_id=$1::uuid) AND status='available'),
 (SELECT count(*)::int FROM commerce.order_fulfillments WHERE order_item_id IN (SELECT id FROM commerce.order_items WHERE order_id=$1::uuid) AND status='pending'),
 (SELECT sold_quantity FROM commerce.products WHERE id=$2::uuid),(SELECT sold_quantity FROM commerce.products WHERE id=$3::uuid),
 (SELECT COALESCE(sum(entry.amount_minor) FILTER(WHERE entry.side='debit'),0)::bigint FROM commerce.ledger_entries entry JOIN commerce.ledger_transactions transaction_value ON transaction_value.id=entry.transaction_id WHERE transaction_value.source_type='commerce_order' AND transaction_value.source_id=$1::uuid),
 (SELECT COALESCE(sum(entry.amount_minor) FILTER(WHERE entry.side='credit'),0)::bigint FROM commerce.ledger_entries entry JOIN commerce.ledger_transactions transaction_value ON transaction_value.id=entry.transaction_id WHERE transaction_value.source_type='commerce_order' AND transaction_value.source_id=$1::uuid)`, orderID, physicalID, virtualID).Scan(&saleRows, &consumed, &entitlementRows, &availableFulfillments, &pendingFulfillments, &physicalSold, &virtualSold, &debit, &credit); err != nil {
		t.Fatal(err)
	}
	if saleRows != 2 || consumed != 1 || entitlementRows != 1 || availableFulfillments != 1 || pendingFulfillments != 1 || physicalSold != 2 || virtualSold != 1 || debit != 2940 || credit != 2940 {
		t.Fatalf("capture sales=%d consumed=%d entitlement=%d available=%d pending=%d sold=%d/%d ledger=%d/%d", saleRows, consumed, entitlementRows, availableFulfillments, pendingFulfillments, physicalSold, virtualSold, debit, credit)
	}
	taxDocuments, err := repository.GetTaxDocuments(ctx, buyerID, orderID)
	if err != nil || len(taxDocuments) != 1 || taxDocuments[0].DocumentType != "receipt" || taxDocuments[0].TaxMinor != 240 || taxDocuments[0].TotalMinor != 2940 || taxDocuments[0].TaxCountry != "CD" || len(taxDocuments[0].Lines) != 2 || len(taxDocuments[0].ContentSHA256) != 64 {
		t.Fatalf("receipt documents=%#v err=%v", taxDocuments, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE commerce.tax_documents SET total_minor=0 WHERE id=$1::uuid`, taxDocuments[0].PublicID); err == nil {
		t.Fatal("immutable tax receipt accepted a direct update")
	}
	purchases, err := repository.ListPurchases(ctx, PurchaseQuery{AccountID: buyerID, Status: "active", Locale: "fr", Page: 1, PerPage: 12})
	if err != nil || purchases.Total != 2 || purchases.Items[0].ItemKind != "product" || purchases.Items[1].ItemKind != "product" || !purchases.Items[0].TaxDocumentReady || !purchases.Items[1].TaxDocumentReady {
		t.Fatalf("product purchases=%#v err=%v", purchases, err)
	}
	fulfillments, err := repository.ListProductFulfillments(ctx, ProductFulfillmentQuery{SellerID: sellerID, Status: "pending", Locale: "fr", Page: 1, PerPage: 20})
	if err != nil || fulfillments.Total != 1 || len(fulfillments.Items) != 1 || fulfillments.Items[0].ShippingAddress == nil || fulfillments.Items[0].ShippingAddress.AddressLine1 != address.AddressLine1 || fulfillments.Items[0].Quantity != 2 {
		t.Fatalf("seller fulfillment=%#v err=%v", fulfillments, err)
	}
	fulfillmentID := fulfillments.Items[0].PublicID
	otherSeller, err := repository.ListProductFulfillments(ctx, ProductFulfillmentQuery{SellerID: adminID, Locale: "fr", Page: 1, PerPage: 20})
	if err != nil || otherSeller.Total != 0 {
		t.Fatalf("another account accessed seller fulfillment=%#v err=%v", otherSeller, err)
	}
	if _, err := repository.UpdateProductFulfillment(ctx, adminID, fulfillmentID, newKey(), "processing", "fr"); err != ErrNotFound {
		t.Fatalf("another account updated seller fulfillment: %v", err)
	}
	for _, nextStatus := range []string{"processing", "shipped", "delivered"} {
		updated, updateErr := repository.UpdateProductFulfillment(ctx, sellerID, fulfillmentID, newKey(), nextStatus, "fr")
		if updateErr != nil || updated.Status != nextStatus || updated.ShippingAddress == nil || updated.ShippingAddress.Recipient != address.Recipient {
			t.Fatalf("fulfillment transition %s=%#v err=%v", nextStatus, updated, updateErr)
		}
	}
	if _, err := repository.UpdateProductFulfillment(ctx, sellerID, fulfillmentID, newKey(), "processing", "fr"); err != ErrPaymentState {
		t.Fatalf("backward fulfillment transition accepted: %v", err)
	}
	var addressAuditLeak int
	if err := pool.QueryRow(ctx, `SELECT
 (SELECT count(*)::int FROM platform.audit_events WHERE actor_public_id=ANY($1::uuid[]) AND changes::text LIKE '%avenue du Commerce%')+
 (SELECT count(*)::int FROM platform.outbox_events WHERE (payload::text LIKE '%avenue du Commerce%' OR metadata::text LIKE '%avenue du Commerce%'))`, actors).Scan(&addressAuditLeak); err != nil || addressAuditLeak != 0 {
		t.Fatalf("delivery address leaked into audit or outbox: %d err=%v", addressAuditLeak, err)
	}

	refundedAt := time.Now().UTC().Format(time.RFC3339Nano)
	refund, err := repository.RefundOfflinePayment(ctx, adminID, paymentID, newKey(), OfflineRefundCreate{ReferenceNumber: "REF-PRODUCT-" + suffix, Reason: "Retour produits QA", RefundedAt: refundedAt, RestockProducts: true})
	if err != nil || refund.Status != "completed" || refund.AmountMinor != 2940 {
		t.Fatalf("refund=%#v err=%v", refund, err)
	}
	taxDocuments, err = repository.GetTaxDocuments(ctx, buyerID, orderID)
	if err != nil || len(taxDocuments) != 2 || taxDocuments[0].DocumentType != "receipt" || taxDocuments[1].DocumentType != "credit_note" || taxDocuments[1].TaxMinor != 240 || taxDocuments[1].TotalMinor != 2940 || len(taxDocuments[1].ContentSHA256) != 64 {
		t.Fatalf("refunded tax documents=%#v err=%v", taxDocuments, err)
	}
	taxSummary, err := repository.GetTaxSummary(ctx, "USD", taxSummaryStart, taxSummaryEnd)
	if err != nil || taxSummary.ReceiptCount != baselineTaxSummary.ReceiptCount+1 || taxSummary.CreditCount != baselineTaxSummary.CreditCount+1 || taxSummary.NetTaxMinor != baselineTaxSummary.NetTaxMinor || taxSummary.NetTotalMinor != baselineTaxSummary.NetTotalMinor {
		t.Fatalf("tax summary=%#v err=%v", taxSummary, err)
	}
	var refundedSales, revokedEntitlements, refundedFulfillments, restockedFulfillments int
	if err := pool.QueryRow(ctx, `SELECT
 (SELECT count(*)::int FROM commerce.sales WHERE order_id=$1::uuid AND status='refunded'),
 (SELECT count(*)::int FROM commerce.product_entitlements WHERE order_item_id IN (SELECT id FROM commerce.order_items WHERE order_id=$1::uuid) AND status='revoked'),
 (SELECT count(*)::int FROM commerce.order_fulfillments WHERE order_item_id IN (SELECT id FROM commerce.order_items WHERE order_id=$1::uuid) AND status='refunded'),
 (SELECT count(*)::int FROM commerce.order_fulfillments WHERE order_item_id IN (SELECT id FROM commerce.order_items WHERE order_id=$1::uuid) AND restocked),
 (SELECT sold_quantity FROM commerce.products WHERE id=$2::uuid),(SELECT sold_quantity FROM commerce.products WHERE id=$3::uuid)`, orderID, physicalID, virtualID).Scan(&refundedSales, &revokedEntitlements, &refundedFulfillments, &restockedFulfillments, &physicalSold, &virtualSold); err != nil {
		t.Fatal(err)
	}
	if refundedSales != 2 || revokedEntitlements != 1 || refundedFulfillments != 2 || restockedFulfillments != 2 || physicalSold != 0 || virtualSold != 0 {
		t.Fatalf("refund projection sales=%d entitlements=%d fulfillments=%d restocked=%d sold=%d/%d", refundedSales, revokedEntitlements, refundedFulfillments, restockedFulfillments, physicalSold, virtualSold)
	}
}
