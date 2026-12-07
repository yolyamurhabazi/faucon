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

func TestEventTicketPaymentIssuesAndRefundsCapacitySafeTickets(t *testing.T) {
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
	adminID, organizerID, buyerID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	eventID, ticketID, freeTicketID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	actors := []string{adminID, organizerID, buyerID}
	keys := []string{}
	newKey := func() string { value := uuid.NewString(); keys = append(keys, value); return value }
	var orderID, freeOrderID, paymentID, paymentAccountID string

	t.Cleanup(func() {
		cleanup := context.Background()
		execCleanup := func(label, query string, args ...any) {
			if _, cleanupErr := pool.Exec(cleanup, query, args...); cleanupErr != nil {
				t.Errorf("cleanup %s: %v", label, cleanupErr)
			}
		}
		for _, cleanupOrderID := range []string{orderID, freeOrderID} {
			if cleanupOrderID == "" {
				continue
			}
			ledgerTx, beginErr := pool.Begin(cleanup)
			if beginErr != nil {
				t.Errorf("begin ledger cleanup: %v", beginErr)
			} else {
				steps := []struct {
					label string
					query string
					args  []any
				}{
					{label: "enable ledger maintenance", query: `SET LOCAL lms.allow_ledger_maintenance='true'`},
					{label: "outbox", query: `DELETE FROM platform.outbox_events WHERE (aggregate_type='commerce_order' AND aggregate_id=$1) OR aggregate_id IN (SELECT id::text FROM commerce.ledger_transactions WHERE source_type='commerce_order' AND source_id=$1::uuid) OR aggregate_id IN (SELECT id::text FROM commerce.refunds WHERE order_id=$1::uuid)`, args: []any{cleanupOrderID}},
					{label: "issued tickets", query: `DELETE FROM community.event_ticket_sales WHERE order_item_id IN (SELECT id FROM commerce.order_items WHERE order_id=$1::uuid)`, args: []any{cleanupOrderID}},
					{label: "sales", query: `DELETE FROM commerce.sales WHERE order_id=$1::uuid`, args: []any{cleanupOrderID}},
					{label: "ledger entries", query: `DELETE FROM commerce.ledger_entries WHERE transaction_id IN (SELECT id FROM commerce.ledger_transactions WHERE (source_type='commerce_order' AND source_id=$1::uuid) OR safe_metadata->>'order_public_id'=$1::text)`, args: []any{cleanupOrderID}},
					{label: "refunds", query: `DELETE FROM commerce.refunds WHERE order_id=$1::uuid`, args: []any{cleanupOrderID}},
					{label: "ledger transactions", query: `DELETE FROM commerce.ledger_transactions WHERE (source_type='commerce_order' AND source_id=$1::uuid) OR safe_metadata->>'order_public_id'=$1::text`, args: []any{cleanupOrderID}},
					{label: "ledger accounts", query: `DELETE FROM commerce.ledger_accounts account WHERE NOT EXISTS(SELECT 1 FROM commerce.ledger_entries entry WHERE entry.ledger_account_id=account.id) AND account.owner_account_id=ANY($1::uuid[])`, args: []any{actors}},
				}
				failed := false
				for _, step := range steps {
					if _, cleanupErr := ledgerTx.Exec(cleanup, step.query, step.args...); cleanupErr != nil {
						t.Errorf("cleanup %s: %v", step.label, cleanupErr)
						failed = true
						break
					}
				}
				if failed {
					_ = ledgerTx.Rollback(cleanup)
				} else if commitErr := ledgerTx.Commit(cleanup); commitErr != nil {
					t.Errorf("commit ledger cleanup: %v", commitErr)
				}
			}
			execCleanup("ticket reservations", `DELETE FROM commerce.event_ticket_reservations WHERE order_item_id IN (SELECT id FROM commerce.order_items WHERE order_id=$1::uuid)`, cleanupOrderID)
			execCleanup("offline request", `DELETE FROM commerce.offline_payment_requests WHERE order_id=$1::uuid`, cleanupOrderID)
			execCleanup("payment attempts", `DELETE FROM commerce.payment_attempts WHERE order_id=$1::uuid`, cleanupOrderID)
			execCleanup("order items", `DELETE FROM commerce.order_items WHERE order_id=$1::uuid`, cleanupOrderID)
			execCleanup("order", `DELETE FROM commerce.orders WHERE id=$1::uuid`, cleanupOrderID)
		}
		execCleanup("audit", `DELETE FROM platform.audit_events WHERE actor_public_id=ANY($1::uuid[])`, actors)
		execCleanup("offline outbox", `DELETE FROM platform.outbox_events WHERE aggregate_type IN ('offline_payment_request','offline_payment_account') AND aggregate_id=ANY($1::text[])`, []string{paymentID, paymentAccountID})
		execCleanup("idempotency", `DELETE FROM platform.idempotency_keys WHERE idempotency_key=ANY($1::text[])`, keys)
		execCleanup("cart", `DELETE FROM commerce.cart_items WHERE event_ticket_id=ANY($1::uuid[])`, []string{ticketID, freeTicketID})
		execCleanup("ticket translations", `DELETE FROM community.event_ticket_translations WHERE ticket_id=ANY($1::uuid[])`, []string{ticketID, freeTicketID})
		execCleanup("ticket", `DELETE FROM community.event_tickets WHERE id=ANY($1::uuid[])`, []string{ticketID, freeTicketID})
		execCleanup("event translations", `DELETE FROM community.event_translations WHERE event_id=$1::uuid`, eventID)
		execCleanup("event", `DELETE FROM community.events WHERE id=$1::uuid`, eventID)
		if paymentAccountID != "" {
			execCleanup("payment account translations", `DELETE FROM commerce.offline_payment_account_translations WHERE account_id=$1::uuid`, paymentAccountID)
			execCleanup("payment account", `DELETE FROM commerce.offline_payment_accounts WHERE id=$1::uuid`, paymentAccountID)
		}
		execCleanup("accounts", `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, actors)
	})

	if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
($1::uuid,$2,'Admin billets QA','active',true),($3::uuid,$4,'Organisateur QA','active',true),($5::uuid,$6,'Acheteur billets QA','active',true)`, adminID, "ticket-admin-"+suffix+"@example.test", organizerID, "ticket-organizer-"+suffix+"@example.test", buyerID, "ticket-buyer-"+suffix+"@example.test"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO community.events(id,creator_id,slug,event_type,status,capacity,purchase_limit,starts_at,ends_at,sales_end_at,currency) VALUES($1::uuid,$2::uuid,$3,'online','published',2,2,CURRENT_TIMESTAMP+INTERVAL '10 days',CURRENT_TIMESTAMP+INTERVAL '10 days 2 hours',CURRENT_TIMESTAMP+INTERVAL '9 days','USD')`, eventID, organizerID, "qa-ticket-event-"+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO community.event_translations(event_id,locale,title,summary) VALUES($1::uuid,'fr','Conférence QA','Billetterie transactionnelle')`, eventID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO community.event_tickets(id,event_id,price_minor,currency,capacity,discount_percent,discount_starts_at,discount_ends_at,enabled) VALUES($1::uuid,$2::uuid,1200,'USD',2,25,CURRENT_TIMESTAMP-INTERVAL '1 day',CURRENT_TIMESTAMP+INTERVAL '1 day',true)`, ticketID, eventID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO community.event_ticket_translations(ticket_id,locale,title) VALUES($1::uuid,'fr','Accès général')`, ticketID); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool, "qa-ticket-private-data-secret-at-least-32-bytes")
	account, err := repository.CreateOfflinePaymentAccount(ctx, adminID, newKey(), OfflinePaymentAccountCreate{Locale: "fr", Title: "Banque billets QA", Currency: "USD", AccountDetails: map[string]string{"Compte": "QA-TICKETS"}})
	if err != nil {
		t.Fatal(err)
	}
	paymentAccountID = account.PublicID
	if _, err := repository.AddEventTicket(ctx, buyerID, ticketID, 3, newKey(), "fr"); !errors.Is(err, ErrEventCapacity) {
		t.Fatalf("ticket capacity was not enforced: %v", err)
	}
	if _, err := repository.AddEventTicket(ctx, organizerID, ticketID, 1, newKey(), "fr"); !errors.Is(err, ErrEventOwner) {
		t.Fatalf("event owner purchase was not rejected: %v", err)
	}
	added, err := repository.AddEventTicket(ctx, buyerID, ticketID, 2, newKey(), "fr")
	if err != nil {
		t.Fatal(err)
	}
	if added.Cart.ItemCount != 2 || len(added.Cart.Items) != 1 || added.Cart.Items[0].EventTicket == nil || added.Cart.Items[0].UnitPriceMinor != 900 || added.Cart.Items[0].TotalMinor != 1800 {
		t.Fatalf("ticket cart=%#v", added.Cart)
	}
	checkout, err := repository.CreateOrder(ctx, buyerID, newKey(), CheckoutInput{Currency: "USD", ItemKind: "event_ticket"}, "fr")
	if err != nil {
		t.Fatal(err)
	}
	orderID = checkout.Order.PublicID
	if checkout.Order.TotalMinor != 1800 || len(checkout.Order.Items) != 1 || checkout.Order.Items[0].EventTicketID != ticketID || !checkout.Order.CanPay {
		t.Fatalf("ticket checkout=%#v", checkout.Order)
	}
	var activeReservations int
	if err := pool.QueryRow(ctx, `SELECT COALESCE(sum(quantity),0)::int FROM commerce.event_ticket_reservations WHERE order_item_id=$1::uuid AND status='active'`, checkout.Order.Items[0].PublicID).Scan(&activeReservations); err != nil || activeReservations != 2 {
		t.Fatalf("active reservation=%d err=%v", activeReservations, err)
	}

	submitted, err := repository.SubmitOfflinePayment(ctx, buyerID, orderID, newKey(), OfflinePaymentSubmit{PaymentAccountID: paymentAccountID, ReferenceNumber: "PAY-TICKET-" + suffix, PaidAt: time.Now().UTC().Format(time.RFC3339Nano)}, "fr")
	if err != nil || submitted.OfflinePayment == nil {
		t.Fatalf("submit=%#v err=%v", submitted, err)
	}
	paymentID = submitted.OfflinePayment.PublicID
	var held, cartRows int
	if err := pool.QueryRow(ctx, `SELECT (SELECT COALESCE(sum(quantity),0)::int FROM commerce.event_ticket_reservations WHERE order_item_id=$1::uuid AND status='held'),(SELECT count(*)::int FROM commerce.cart_items WHERE account_id=$2::uuid AND event_ticket_id=$3::uuid)`, checkout.Order.Items[0].PublicID, buyerID, ticketID).Scan(&held, &cartRows); err != nil || held != 2 || cartRows != 0 {
		t.Fatalf("held=%d cart=%d err=%v", held, cartRows, err)
	}

	approved, err := repository.ReviewOfflinePayment(ctx, adminID, paymentID, newKey(), OfflinePaymentReview{Decision: "approve"})
	if err != nil || approved.Status != "approved" {
		t.Fatalf("approve=%#v err=%v", approved, err)
	}
	var saleRows, ticketRows, consumed, eventSales int
	var debit, credit int64
	if err := pool.QueryRow(ctx, `SELECT
 (SELECT count(*)::int FROM commerce.sales WHERE order_id=$1::uuid AND item_kind='event_ticket' AND status='active'),
 (SELECT count(*)::int FROM community.event_ticket_sales WHERE order_item_id=$2::uuid AND status='active'),
 (SELECT COALESCE(sum(quantity),0)::int FROM commerce.event_ticket_reservations WHERE order_item_id=$2::uuid AND status='consumed'),
 (SELECT sales_count::int FROM community.events WHERE id=$3::uuid),
 (SELECT COALESCE(sum(entry.amount_minor) FILTER(WHERE entry.side='debit'),0)::bigint FROM commerce.ledger_entries entry JOIN commerce.ledger_transactions transaction_value ON transaction_value.id=entry.transaction_id WHERE transaction_value.source_type='commerce_order' AND transaction_value.source_id=$1::uuid),
 (SELECT COALESCE(sum(entry.amount_minor) FILTER(WHERE entry.side='credit'),0)::bigint FROM commerce.ledger_entries entry JOIN commerce.ledger_transactions transaction_value ON transaction_value.id=entry.transaction_id WHERE transaction_value.source_type='commerce_order' AND transaction_value.source_id=$1::uuid)`, orderID, checkout.Order.Items[0].PublicID, eventID).Scan(&saleRows, &ticketRows, &consumed, &eventSales, &debit, &credit); err != nil {
		t.Fatal(err)
	}
	if saleRows != 1 || ticketRows != 2 || consumed != 2 || eventSales != 2 || debit != 1800 || credit != 1800 {
		t.Fatalf("capture sales=%d tickets=%d consumed=%d event=%d ledger=%d/%d", saleRows, ticketRows, consumed, eventSales, debit, credit)
	}
	purchases, err := repository.ListPurchases(ctx, PurchaseQuery{AccountID: buyerID, Status: "active", Locale: "fr", Page: 1, PerPage: 12})
	if err != nil || purchases.Total != 1 || purchases.Items[0].ItemKind != "event_ticket" || purchases.Items[0].EventID != eventID {
		t.Fatalf("ticket purchases=%#v err=%v", purchases, err)
	}

	refund, err := repository.RefundOfflinePayment(ctx, adminID, paymentID, newKey(), OfflineRefundCreate{ReferenceNumber: "REF-TICKET-" + suffix, Reason: "Annulation billet QA", RefundedAt: time.Now().UTC().Format(time.RFC3339Nano)})
	if err != nil || refund.Status != "completed" || refund.AmountMinor != 1800 {
		t.Fatalf("refund=%#v err=%v", refund, err)
	}
	var refundedSaleRows, refundedTicketRows int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*)::int FROM commerce.sales WHERE order_id=$1::uuid AND status='refunded'),(SELECT count(*)::int FROM community.event_ticket_sales WHERE order_item_id=$2::uuid AND status='refunded'),(SELECT sales_count::int FROM community.events WHERE id=$3::uuid)`, orderID, checkout.Order.Items[0].PublicID, eventID).Scan(&refundedSaleRows, &refundedTicketRows, &eventSales); err != nil {
		t.Fatal(err)
	}
	if refundedSaleRows != 1 || refundedTicketRows != 2 || eventSales != 0 {
		t.Fatalf("refund projection sales=%d tickets=%d event=%d", refundedSaleRows, refundedTicketRows, eventSales)
	}

	if _, err := pool.Exec(ctx, `INSERT INTO community.event_tickets(id,event_id,price_minor,currency,capacity,enabled,display_order) VALUES($1::uuid,$2::uuid,0,'USD',2,true,2)`, freeTicketID, eventID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO community.event_ticket_translations(ticket_id,locale,title) VALUES($1::uuid,'fr','Invitation gratuite')`, freeTicketID); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.AddEventTicket(ctx, buyerID, freeTicketID, 1, newKey(), "fr"); err != nil {
		t.Fatal(err)
	}
	complimentary, err := repository.CreateOrder(ctx, buyerID, newKey(), CheckoutInput{Currency: "USD", ItemKind: "event_ticket"}, "fr")
	if err != nil {
		t.Fatal(err)
	}
	freeOrderID = complimentary.Order.PublicID
	if complimentary.Order.Status != "paid" || complimentary.Order.TotalMinor != 0 || complimentary.Order.CanPay || len(complimentary.Order.PaymentMethods) != 0 || len(complimentary.Order.Items) != 1 {
		t.Fatalf("complimentary ticket order=%#v", complimentary.Order)
	}
	var freeSales, freeTickets, freeConsumed, freeLedger, freeAttempts int
	if err := pool.QueryRow(ctx, `SELECT
 (SELECT count(*)::int FROM commerce.sales WHERE order_id=$1::uuid AND item_kind='event_ticket' AND payment_method='complimentary' AND status='active'),
 (SELECT count(*)::int FROM community.event_ticket_sales WHERE order_item_id=$2::uuid AND status='active'),
 (SELECT COALESCE(sum(quantity),0)::int FROM commerce.event_ticket_reservations WHERE order_item_id=$2::uuid AND status='consumed'),
 (SELECT count(*)::int FROM commerce.ledger_transactions WHERE source_type='commerce_order' AND source_id=$1::uuid),
 (SELECT count(*)::int FROM commerce.payment_attempts WHERE order_id=$1::uuid)`, freeOrderID, complimentary.Order.Items[0].PublicID).Scan(&freeSales, &freeTickets, &freeConsumed, &freeLedger, &freeAttempts); err != nil {
		t.Fatal(err)
	}
	if freeSales != 1 || freeTickets != 1 || freeConsumed != 1 || freeLedger != 0 || freeAttempts != 0 {
		t.Fatalf("complimentary projection sales=%d tickets=%d consumed=%d ledger=%d attempts=%d", freeSales, freeTickets, freeConsumed, freeLedger, freeAttempts)
	}
}
