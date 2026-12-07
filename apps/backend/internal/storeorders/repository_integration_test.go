package storeorders

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"lms.local/platform/internal/commerce"
)

// Le test monte une commande payée de deux lignes, avec sa transaction de
// capture équilibrée, puis rembourse une seule ligne et vérifie que le grand
// livre reste juste : la part remboursée est exactement celle de la ligne, et
// l'autre ligne n'est pas touchée.
func TestStoreOrderAdministrationRefundsOneLineExactly(t *testing.T) {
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
	categoryID := uuid.NewString()
	physicalID, virtualID := uuid.NewString(), uuid.NewString()
	orderID := uuid.NewString()
	physicalItemID, virtualItemID := uuid.NewString(), uuid.NewString()
	attemptID := uuid.NewString()
	captureID := uuid.NewString()
	cashAccountID, payableID, revenueID, taxAccountID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()

	for _, account := range []struct{ id, name string }{{adminID, "Admin commandes QA " + marker}, {sellerID, "Vendeur commandes QA " + marker}, {buyerID, "Acheteur commandes QA " + marker}} {
		if _, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,$3,'active',true)`,
			account.id, "store-order-"+account.id[:8]+"-"+marker+"@example.test", account.name); err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, `INSERT INTO identity.account_credentials(account_id,auth_version) VALUES($1::uuid,1)`, account.id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = pool.Exec(ctx, `INSERT INTO commerce.product_categories(id,slug,enabled,display_order,icon,created_by) VALUES($1::uuid,$2,true,1,'shopping-bag',$3::uuid)`,
		categoryID, "qa-order-category-"+marker, adminID); err != nil {
		t.Fatal(err)
	}
	// Un produit physique à stock compté, et un produit virtuel.
	for _, product := range []struct {
		id, kind string
		price    int64
	}{{physicalID, "physical", 10_000}, {virtualID, "virtual", 5_000}} {
		if _, err = pool.Exec(ctx, `INSERT INTO commerce.products(id,creator_account_id,category_id,slug,product_type,status,currency,price_minor,unlimited_inventory,inventory,sold_quantity,published_at,created_at,updated_at)
VALUES($1::uuid,$2::uuid,$3::uuid,$4,$5,'active','EUR',$6,false,10,2,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`,
			product.id, sellerID, categoryID, "qa-order-"+product.kind+"-"+marker, product.kind, product.price); err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, `INSERT INTO commerce.product_translations(product_id,locale,title,summary,description) VALUES($1::uuid,'fr',$2,'Resume','Description')`,
			product.id, "Produit "+product.kind+" QA "+marker); err != nil {
			t.Fatal(err)
		}
	}

	defer func() {
		cleanup := context.Background()
		// Le nettoyage financier exige le déverrouillage QA, qui n'existe que
		// sur une base dont le nom finit par _test.
		tx, beginErr := pool.Begin(cleanup)
		if beginErr == nil {
			_, _ = tx.Exec(cleanup, `SET LOCAL lms.allow_ledger_maintenance='true'`)
			_, _ = tx.Exec(cleanup, `DELETE FROM platform.outbox_events WHERE aggregate_type IN ('commerce_ledger_transaction','store_order','store_order_refund','commerce_order_fulfillment','commerce_tax_document')`)
			_, _ = tx.Exec(cleanup, `DELETE FROM commerce.product_entitlements WHERE order_item_id=ANY($1::uuid[])`, []string{physicalItemID, virtualItemID})
			_, _ = tx.Exec(cleanup, `DELETE FROM commerce.order_fulfillments WHERE order_item_id=ANY($1::uuid[])`, []string{physicalItemID, virtualItemID})
			_, _ = tx.Exec(cleanup, `DELETE FROM commerce.sales WHERE order_id=$1::uuid`, orderID)
			_, _ = tx.Exec(cleanup, `DELETE FROM commerce.ledger_entries WHERE transaction_id IN (SELECT id FROM commerce.ledger_transactions WHERE id=$1::uuid OR reversal_of=$1::uuid)`, captureID)
			_, _ = tx.Exec(cleanup, `DELETE FROM commerce.refunds WHERE order_id=$1::uuid`, orderID)
			_, _ = tx.Exec(cleanup, `DELETE FROM commerce.ledger_transactions WHERE id=$1::uuid OR reversal_of=$1::uuid`, captureID)
			_, _ = tx.Exec(cleanup, `DELETE FROM commerce.ledger_accounts WHERE id=ANY($1::uuid[])`, []string{cashAccountID, payableID, revenueID, taxAccountID})
			_, _ = tx.Exec(cleanup, `DELETE FROM commerce.order_items WHERE order_id=$1::uuid`, orderID)
			_, _ = tx.Exec(cleanup, `DELETE FROM commerce.orders WHERE id=$1::uuid`, orderID)
			_, _ = tx.Exec(cleanup, `DELETE FROM commerce.payment_attempts WHERE id=$1::uuid`, attemptID)
			_ = tx.Commit(cleanup)
		}
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.products WHERE creator_account_id=$1::uuid`, sellerID)
		_, _ = pool.Exec(cleanup, `DELETE FROM commerce.product_categories WHERE id=$1::uuid`, categoryID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.audit_events WHERE actor_public_id=$1::uuid`, adminID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.idempotency_keys WHERE owner_public_id=$1::uuid`, adminID)
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, []string{adminID, sellerID, buyerID})
	}()

	// La commande : 10 000 + 5 000, taxe 1 000 sur la ligne physique.
	const physicalTotal, virtualTotal = int64(11_000), int64(5_000)
	const orderTotal = physicalTotal + virtualTotal
	if _, err = pool.Exec(ctx, `INSERT INTO commerce.orders(id,account_id,status,currency,subtotal_minor,tax_minor,total_minor,cart_fingerprint,expires_at,paid_at)
VALUES($1::uuid,$2::uuid,'paid','EUR',15000,1000,$3,$4,CURRENT_TIMESTAMP+INTERVAL '1 day',CURRENT_TIMESTAMP)`,
		orderID, buyerID, orderTotal, "qa-order-"+marker); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO commerce.payment_attempts(id,order_id,provider,status,amount_minor,currency,idempotency_key)
VALUES($1::uuid,$2::uuid,'offline','captured',$3,'EUR',$4::uuid)`, attemptID, orderID, orderTotal, uuid.NewString()); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		id, product, kind         string
		unit, tax, taxRate, total int64
	}{
		// subtotal = unit x 2, et total = subtotal + taxe : la base exige la
		// coherence, et un instantane de taxe complet des que la taxe existe.
		{physicalItemID, physicalID, "physical", 5_000, 1_000, 1_000, physicalTotal},
		{virtualItemID, virtualID, "virtual", 2_500, 0, 0, virtualTotal},
	} {
		var taxName any
		if item.tax > 0 {
			taxName = "TVA QA"
		}
		if _, err = pool.Exec(ctx, `INSERT INTO commerce.order_items(id,order_id,item_kind,product_id,product_type_snapshot,seller_account_id,title_snapshot,quantity,unit_price_minor,subtotal_minor,tax_minor,tax_base_minor,tax_name_snapshot,tax_rate_basis_points_snapshot,total_minor,commission_basis_points_snapshot,buyer_message)
VALUES($1::uuid,$2::uuid,'product',$3::uuid,$4,$5::uuid,$6,2,$7,$8,$9,$10,$11,$12,$13,1500,$14)`,
			item.id, orderID, item.product, item.kind, sellerID, "Produit QA", item.unit, item.unit*2,
			item.tax, item.unit*2, taxName, item.taxRate, item.total,
			"Merci de livrer avant vendredi."); err != nil {
			t.Fatal(err)
		}
	}

	// La transaction de capture, équilibrée : débit trésorerie = total, et au
	// crédit les deux nets vendeur, la commission et la taxe.
	if _, err = pool.Exec(ctx, `INSERT INTO commerce.ledger_accounts(id,account_key,owner_account_id,account_type,purpose,currency) VALUES
($1::uuid,$5,NULL,'asset','offline_clearing','EUR'),
($2::uuid,$6,$9::uuid,'liability','seller_payable','EUR'),
($3::uuid,$7,NULL,'revenue','platform_revenue','EUR'),
($4::uuid,$8,NULL,'liability','tax_payable','EUR')`,
		cashAccountID, payableID, revenueID, taxAccountID,
		"asset:offline:clearing:EUR:"+marker, "liability:seller-payable:"+sellerID+":EUR", "revenue:platform:EUR:"+marker, "liability:tax-payable:EUR:"+marker,
		sellerID); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO commerce.ledger_transactions(id,source_type,source_id,event_type,currency,status,created_by,idempotency_key,safe_metadata,posted_at)
VALUES($1::uuid,'commerce_order',$2::uuid,'payment_captured','EUR','draft',$3::uuid,$4::uuid,jsonb_build_object('provider','offline','order_public_id',$2::text),NULL)`,
		captureID, orderID, adminID, uuid.NewString()); err != nil {
		t.Fatal(err)
	}
	physicalNet := physicalTotal - 1_000 - 1_500
	virtualNet := virtualTotal - 750
	for index, entry := range []struct {
		account, side string
		amount        int64
	}{
		{cashAccountID, "debit", orderTotal},
		{payableID, "credit", physicalNet},
		{payableID, "credit", virtualNet},
		{revenueID, "credit", 2_250},
		{taxAccountID, "credit", 1_000},
	} {
		if _, err = pool.Exec(ctx, `INSERT INTO commerce.ledger_entries(transaction_id,ledger_account_id,sequence,side,amount_minor,memo)
VALUES($1::uuid,$2::uuid,$3,$4,$5,'QA')`, captureID, entry.account, index+1, entry.side, entry.amount); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = pool.Exec(ctx, `UPDATE commerce.ledger_transactions SET status='posted',posted_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, captureID); err != nil {
		t.Fatal(err)
	}

	// Les deux ventes et leurs livraisons.
	var physicalSaleID, virtualSaleID string
	for _, sale := range []struct {
		itemID, product, kind               string
		amount, tax, commission, total, net int64
		target                              *string
	}{
		{physicalItemID, physicalID, "physical", 10_000, 1_000, 1_500, physicalTotal, physicalNet, &physicalSaleID},
		{virtualItemID, virtualID, "virtual", 5_000, 0, 750, virtualTotal, virtualNet, &virtualSaleID},
	} {
		if err = pool.QueryRow(ctx, `INSERT INTO commerce.sales(order_id,order_item_id,payment_attempt_id,ledger_transaction_id,buyer_account_id,seller_account_id,product_id,product_type_snapshot,item_kind,payment_method,status,currency,amount_minor,discount_minor,tax_minor,shipping_minor,commission_minor,total_minor,seller_net_minor,access_granted,sold_at)
VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5::uuid,$6::uuid,$7::uuid,$8,'product','offline','active','EUR',$9,0,$10,0,$11,$12,$13,$14,CURRENT_TIMESTAMP) RETURNING id::text`,
			orderID, sale.itemID, attemptID, captureID, buyerID, sellerID, sale.product, sale.kind,
			sale.amount, sale.tax, sale.commission, sale.total, sale.net, sale.kind == "virtual").Scan(sale.target); err != nil {
			t.Fatal(err)
		}
		status, availableAt := "pending", any(nil)
		if sale.kind == "virtual" {
			status, availableAt = "available", any("now")
			if _, err = pool.Exec(ctx, `INSERT INTO commerce.product_entitlements(product_id,account_id,order_item_id,source_kind,source_reference,status,granted_at)
VALUES($1::uuid,$2::uuid,$3::uuid,'purchase',$3::uuid::text,'active',CURRENT_TIMESTAMP)`, sale.product, buyerID, sale.itemID); err != nil {
				t.Fatal(err)
			}
		}
		if availableAt == nil {
			if _, err = pool.Exec(ctx, `INSERT INTO commerce.order_fulfillments(order_item_id,product_id,buyer_account_id,seller_account_id,fulfillment_kind,status,quantity)
VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5,$6,2)`, sale.itemID, sale.product, buyerID, sellerID, sale.kind, status); err != nil {
				t.Fatal(err)
			}
		} else if _, err = pool.Exec(ctx, `INSERT INTO commerce.order_fulfillments(order_item_id,product_id,buyer_account_id,seller_account_id,fulfillment_kind,status,quantity,available_at)
VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5,$6,2,CURRENT_TIMESTAMP)`, sale.itemID, sale.product, buyerID, sellerID, sale.kind, status); err != nil {
			t.Fatal(err)
		}
	}

	repository := NewPostgresRepository(pool, commerce.NewPostgresRepository(pool, "0123456789abcdef0123456789abcdef"))

	// La liste rend les deux lignes, avec le message de l'acheteur conservé.
	page, err := repository.List(ctx, Query{Search: marker, Page: 1, PerPage: 10})
	if err != nil {
		t.Fatal(err)
	}
	if page.Page.Total != 2 {
		t.Fatalf("two order lines expected: %#v", page.Page)
	}
	if page.Summary.GrossMinor != orderTotal || page.Summary.Active != 2 || page.Summary.Refunded != 0 {
		t.Fatalf("unexpected summary: %#v", page.Summary)
	}
	for _, line := range page.Items {
		if line.BuyerMessage != "Merci de livrer avant vendredi." {
			t.Fatalf("the buyer message must be kept: %q", line.BuyerMessage)
		}
		if line.OrderTotalMinor != orderTotal || line.OrderRefundedMinor != 0 {
			t.Fatalf("unexpected order figures: %#v", line)
		}
	}

	// Le code de suivi : refusé sur une livraison virtuelle, accepté sur la
	// physique, et il expédie la livraison.
	if _, err = repository.SetTrackingCode(ctx, TrackingCommand{ActorID: adminID, SaleID: virtualSaleID,
		IdempotencyKey: uuid.NewString(), TrackingCode: "XYZ-123"}); !errors.Is(err, ErrNotShippable) {
		t.Fatalf("a virtual fulfillment carries no tracking code, got %v", err)
	}
	trackingKey := uuid.NewString()
	tracked, err := repository.SetTrackingCode(ctx, TrackingCommand{ActorID: adminID, SaleID: physicalSaleID,
		IdempotencyKey: trackingKey, TrackingCode: "COLIS-" + marker})
	if err != nil {
		t.Fatal(err)
	}
	if tracked.Line.TrackingCode != "COLIS-"+marker || tracked.Line.FulfillmentStatus != "shipped" || tracked.Line.TrackingSetAt == nil {
		t.Fatalf("the tracking code must ship and trace: %#v", tracked.Line)
	}
	replayedTracking, err := repository.SetTrackingCode(ctx, TrackingCommand{ActorID: adminID, SaleID: physicalSaleID,
		IdempotencyKey: trackingKey, TrackingCode: "COLIS-" + marker})
	if err != nil || !replayedTracking.Reused {
		t.Fatalf("tracking replay must be exact: %#v %v", replayedTracking, err)
	}

	// Le remboursement de la ligne physique, avec remise en stock.
	var inventoryBefore, soldBefore int
	if err = pool.QueryRow(ctx, `SELECT inventory,sold_quantity FROM commerce.products WHERE id=$1::uuid`, physicalID).Scan(&inventoryBefore, &soldBefore); err != nil {
		t.Fatal(err)
	}
	refundKey := uuid.NewString()
	refund, err := repository.Refund(ctx, RefundCommand{ActorID: adminID, SaleID: physicalSaleID,
		IdempotencyKey: refundKey, Reason: "Colis endommage", Restock: true})
	if err != nil {
		t.Fatal(err)
	}
	if refund.AmountMinor != physicalTotal || refund.SellerNetMinor != physicalNet || refund.CommissionMinor != 1_500 || refund.TaxMinor != 1_000 {
		t.Fatalf("the refund must mirror the line exactly: %#v", refund)
	}
	if !refund.Restocked {
		t.Fatal("a physical line with counted stock must be restocked")
	}

	// Le grand livre reste juste : la transaction de réversion est équilibrée
	// et porte exactement le total de la ligne.
	var debits, credits int64
	if err = pool.QueryRow(ctx, `SELECT COALESCE(sum(amount_minor) FILTER (WHERE side='debit'),0)::bigint,
COALESCE(sum(amount_minor) FILTER (WHERE side='credit'),0)::bigint
FROM commerce.ledger_entries WHERE transaction_id=$1::uuid`, refund.ReversalTransactionID).Scan(&debits, &credits); err != nil {
		t.Fatal(err)
	}
	if debits != physicalTotal || credits != physicalTotal {
		t.Fatalf("the reversal must balance at the line total: %d debits, %d credits", debits, credits)
	}
	// Et la capture reste postée : on contre-balance, on ne réécrit pas.
	var captureStatus string
	if err = pool.QueryRow(ctx, `SELECT status FROM commerce.ledger_transactions WHERE id=$1::uuid`, captureID).Scan(&captureStatus); err != nil {
		t.Fatal(err)
	}
	if captureStatus != "posted" {
		t.Fatalf("the capture must stay posted, got %q", captureStatus)
	}

	// Le stock est rendu, et la vente virtuelle n'a pas bougé.
	var inventoryAfter, soldAfter int
	if err = pool.QueryRow(ctx, `SELECT inventory,sold_quantity FROM commerce.products WHERE id=$1::uuid`, physicalID).Scan(&inventoryAfter, &soldAfter); err != nil {
		t.Fatal(err)
	}
	if inventoryAfter != inventoryBefore+2 || soldAfter != soldBefore-2 {
		t.Fatalf("stock must come back: %d -> %d, sold %d -> %d", inventoryBefore, inventoryAfter, soldBefore, soldAfter)
	}
	virtualLine, err := repository.Find(ctx, virtualSaleID)
	if err != nil {
		t.Fatal(err)
	}
	if virtualLine.SaleStatus != "active" {
		t.Fatalf("the other line must be untouched: %#v", virtualLine.SaleStatus)
	}

	// La commande n'est pas remboursée tant qu'une ligne reste active.
	var orderStatus string
	if err = pool.QueryRow(ctx, `SELECT status FROM commerce.orders WHERE id=$1::uuid`, orderID).Scan(&orderStatus); err != nil {
		t.Fatal(err)
	}
	if orderStatus != "paid" {
		t.Fatalf("a partially refunded order stays paid, got %q", orderStatus)
	}

	// Le rejeu est exact, et un second remboursement est refusé — c'est ce que
	// la source ne vérifiait pas.
	replayedRefund, err := repository.Refund(ctx, RefundCommand{ActorID: adminID, SaleID: physicalSaleID,
		IdempotencyKey: refundKey, Reason: "Colis endommage", Restock: true})
	if err != nil || replayedRefund.RefundID != refund.RefundID {
		t.Fatalf("refund replay must be exact: %#v %v", replayedRefund, err)
	}
	if _, err = repository.Refund(ctx, RefundCommand{ActorID: adminID, SaleID: physicalSaleID,
		IdempotencyKey: uuid.NewString(), Reason: "Encore", Restock: false}); !errors.Is(err, ErrAlreadyRefunded) {
		t.Fatalf("a second refund must be refused, got %v", err)
	}

	// Rembourser la seconde ligne révoque l'accès et clôt la commande.
	if _, err = repository.Refund(ctx, RefundCommand{ActorID: adminID, SaleID: virtualSaleID,
		IdempotencyKey: uuid.NewString(), Reason: "Produit indisponible", Restock: false}); err != nil {
		t.Fatal(err)
	}
	var revoked int
	if err = pool.QueryRow(ctx, `SELECT count(*)::int FROM commerce.product_entitlements WHERE order_item_id=$1::uuid AND status='revoked' AND revoked_by=$2::uuid`, virtualItemID, adminID).Scan(&revoked); err != nil {
		t.Fatal(err)
	}
	if revoked != 1 {
		t.Fatalf("a refunded virtual line must revoke its entitlement, got %d", revoked)
	}
	if err = pool.QueryRow(ctx, `SELECT status FROM commerce.orders WHERE id=$1::uuid`, orderID).Scan(&orderStatus); err != nil {
		t.Fatal(err)
	}
	if orderStatus != "refunded" {
		t.Fatalf("an order whose every line is refunded is refunded, got %q", orderStatus)
	}

	// La somme remboursée n'excède jamais le total de la commande.
	var refundedTotal int64
	if err = pool.QueryRow(ctx, `SELECT COALESCE(sum(amount_minor),0)::bigint FROM commerce.refunds WHERE order_id=$1::uuid AND status='completed'`, orderID).Scan(&refundedTotal); err != nil {
		t.Fatal(err)
	}
	if refundedTotal != orderTotal {
		t.Fatalf("the refunds must add up to the order total: %d of %d", refundedTotal, orderTotal)
	}

	// La synthèse suit.
	after, err := repository.List(ctx, Query{Search: marker, Page: 1, PerPage: 10})
	if err != nil {
		t.Fatal(err)
	}
	if after.Summary.Refunded != 2 || after.Summary.Active != 0 || after.Summary.RefundedMinor != orderTotal {
		t.Fatalf("unexpected summary after refunds: %#v", after.Summary)
	}
	if after.Summary.SellerNetMinor != 0 || after.Summary.CommissionMinor != 0 {
		t.Fatalf("a fully refunded order leaves no net and no commission: %#v", after.Summary)
	}

	// Un code de suivi ne s'ajoute plus sur une livraison remboursée.
	if _, err = repository.SetTrackingCode(ctx, TrackingCommand{ActorID: adminID, SaleID: physicalSaleID,
		IdempotencyKey: uuid.NewString(), TrackingCode: "AUTRE-" + marker}); !errors.Is(err, ErrRefundState) {
		t.Fatalf("a refunded fulfillment is no longer shippable, got %v", err)
	}

	// La facture rend les données, pas du HTML.
	invoice, err := repository.Invoice(ctx, virtualSaleID)
	if err != nil {
		t.Fatal(err)
	}
	if invoice.Line.SaleID != virtualSaleID || invoice.BuyerEmail == "" || invoice.SellerEmail == "" {
		t.Fatalf("unexpected invoice: %#v", invoice)
	}

	// Export borné et complet.
	exported, err := repository.Export(ctx, Query{Search: marker})
	if err != nil || len(exported) != 2 {
		t.Fatalf("unexpected export: %d lines, %v", len(exported), err)
	}

	// Journal sans donnée personnelle : ni code de suivi, ni nom, ni adresse.
	var audits, outbox, leaked int
	if err = pool.QueryRow(ctx, `SELECT
(SELECT count(*)::int FROM platform.audit_events WHERE actor_public_id=$1::uuid),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type IN ('store_order','store_order_refund')),
(SELECT count(*)::int FROM platform.outbox_events WHERE aggregate_type IN ('store_order','store_order_refund')
  AND (payload::text ILIKE '%colis%' OR payload::text ILIKE '%acheteur%' OR payload::text ILIKE '%vendredi%'))`, adminID).
		Scan(&audits, &outbox, &leaked); err != nil {
		t.Fatal(err)
	}
	if audits < 3 || outbox < 3 || leaked != 0 {
		t.Fatalf("unexpected journal: %d audits, %d outbox, %d leaked", audits, outbox, leaked)
	}
}
