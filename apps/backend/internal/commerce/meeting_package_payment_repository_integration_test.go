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

func TestMeetingPackageCheckoutCreatesSessionsAndRefundRevokesAccess(t *testing.T) {
	databaseURL := os.Getenv("LMS_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("LMS_TEST_POSTGRES_URL is not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	suffix := fmt.Sprint(time.Now().UnixNano())
	adminID, creatorID, buyerID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	packageID := uuid.NewString()
	actors := []string{adminID, creatorID, buyerID}
	var orderID, paymentID, paymentAccountID string
	keys := []string{}
	newKey := func() string { value := uuid.NewString(); keys = append(keys, value); return value }

	t.Cleanup(func() {
		background := context.Background()
		_, _ = pool.Exec(background, `DELETE FROM learning.meeting_package_sessions WHERE meeting_package_sale_id IN (SELECT id FROM learning.meeting_package_sales WHERE meeting_package_id=$1::uuid)`, packageID)
		_, _ = pool.Exec(background, `DELETE FROM platform.outbox_events WHERE aggregate_type='learning_meeting_package_sale' AND payload->>'meeting_package_public_id'=$1`, packageID)
		_, _ = pool.Exec(background, `DELETE FROM learning.meeting_package_sales WHERE meeting_package_id=$1::uuid`, packageID)
		if orderID != "" {
			tx, txErr := pool.Begin(background)
			if txErr == nil {
				_, _ = tx.Exec(background, `SET LOCAL lms.allow_ledger_maintenance='true'`)
				_, _ = tx.Exec(background, `DELETE FROM platform.outbox_events WHERE aggregate_type IN ('commerce_ledger_transaction','commerce_refund') AND (payload->>'order_public_id'=$1 OR aggregate_id IN (SELECT id::text FROM commerce.refunds WHERE order_id=$1::uuid))`, orderID)
				_, _ = tx.Exec(background, `DELETE FROM commerce.sales WHERE order_id=$1::uuid`, orderID)
				_, _ = tx.Exec(background, `DELETE FROM commerce.ledger_entries WHERE transaction_id IN (SELECT id FROM commerce.ledger_transactions WHERE (source_type='commerce_order' AND source_id=$1::uuid) OR safe_metadata->>'order_public_id'=$1)`, orderID)
				_, _ = tx.Exec(background, `DELETE FROM commerce.refunds WHERE order_id=$1::uuid`, orderID)
				_, _ = tx.Exec(background, `DELETE FROM commerce.ledger_transactions WHERE (source_type='commerce_order' AND source_id=$1::uuid) OR safe_metadata->>'order_public_id'=$1`, orderID)
				_, _ = tx.Exec(background, `DELETE FROM commerce.ledger_accounts account WHERE NOT EXISTS(SELECT 1 FROM commerce.ledger_entries entry WHERE entry.ledger_account_id=account.id) AND (account.owner_account_id=ANY($1::uuid[]) OR account.purpose='offline_clearing')`, actors)
				_ = tx.Commit(background)
			}
			_, _ = pool.Exec(background, `DELETE FROM commerce.offline_payment_requests WHERE order_id=$1::uuid`, orderID)
			_, _ = pool.Exec(background, `DELETE FROM commerce.payment_attempts WHERE order_id=$1::uuid`, orderID)
			_, _ = pool.Exec(background, `DELETE FROM platform.outbox_events WHERE aggregate_type='commerce_order' AND aggregate_id=$1`, orderID)
			_, _ = pool.Exec(background, `DELETE FROM commerce.order_items WHERE order_id=$1::uuid`, orderID)
			_, _ = pool.Exec(background, `DELETE FROM commerce.orders WHERE id=$1::uuid`, orderID)
		}
		_, _ = pool.Exec(background, `DELETE FROM platform.audit_events WHERE actor_public_id=ANY($1::uuid[])`, actors)
		_, _ = pool.Exec(background, `DELETE FROM platform.outbox_events WHERE aggregate_type IN ('offline_payment_request','offline_payment_account','commerce_cart_item') AND (aggregate_id=$1 OR aggregate_id=$2 OR payload->>'meeting_package_public_id'=$3)`, paymentID, paymentAccountID, packageID)
		_, _ = pool.Exec(background, `DELETE FROM platform.idempotency_keys WHERE idempotency_key=ANY($1::text[])`, keys)
		_, _ = pool.Exec(background, `DELETE FROM commerce.cart_items WHERE meeting_package_id=$1::uuid`, packageID)
		_, _ = pool.Exec(background, `DELETE FROM learning.meeting_package_translations WHERE meeting_package_id=$1::uuid`, packageID)
		_, _ = pool.Exec(background, `DELETE FROM learning.meeting_packages WHERE id=$1::uuid`, packageID)
		if paymentAccountID != "" {
			_, _ = pool.Exec(background, `DELETE FROM commerce.offline_payment_account_translations WHERE account_id=$1::uuid`, paymentAccountID)
			_, _ = pool.Exec(background, `DELETE FROM commerce.offline_payment_accounts WHERE id=$1::uuid`, paymentAccountID)
		}
		_, _ = pool.Exec(background, `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, actors)
	})

	if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
($1::uuid,$2,'Admin forfait QA','active',true),($3::uuid,$4,'Mentor forfait QA','active',true),($5::uuid,$6,'Apprenant forfait QA','active',true)`,
		adminID, "meeting-admin-"+suffix+"@example.test", creatorID, "meeting-creator-"+suffix+"@example.test", buyerID, "meeting-buyer-"+suffix+"@example.test"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.meeting_packages(id,creator_id,duration_quantity,duration_unit,session_count,session_duration_minutes,currency,price_minor,discount_percent,enabled)
VALUES($1::uuid,$2::uuid,2,'month',3,45,'USD',10000,20,true)`, packageID, creatorID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.meeting_package_translations(meeting_package_id,locale,title) VALUES($1::uuid,'fr','Accompagnement carrière QA')`, packageID); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool)
	account, err := repository.CreateOfflinePaymentAccount(ctx, adminID, newKey(), OfflinePaymentAccountCreate{Locale: "fr", Title: "Banque forfait QA", Currency: "USD", AccountDetails: map[string]string{"Compte": "QA-MEETING"}})
	if err != nil {
		t.Fatal(err)
	}
	paymentAccountID = account.PublicID
	if _, err := repository.AcquireMeetingPackage(ctx, buyerID, packageID, newKey(), "fr"); !errors.Is(err, ErrMeetingPackagePaid) {
		t.Fatalf("paid package free acquisition error=%v", err)
	}

	addKey := newKey()
	added, err := repository.AddMeetingPackage(ctx, buyerID, packageID, addKey, "fr")
	if err != nil || !added.Created || added.Cart.ItemCount != 1 || len(added.Cart.Items) != 1 || added.Cart.Items[0].MeetingPackage == nil || added.Cart.Items[0].UnitPriceMinor != 8000 {
		t.Fatalf("meeting package cart=%#v err=%v", added, err)
	}
	replayed, err := repository.AddMeetingPackage(ctx, buyerID, packageID, addKey, "fr")
	if err != nil || replayed.ItemPublicID != added.ItemPublicID {
		t.Fatalf("meeting package replay=%#v err=%v", replayed, err)
	}

	checkout, err := repository.CreateOrder(ctx, buyerID, newKey(), CheckoutInput{Currency: "USD", ItemKind: "meeting_package"}, "fr")
	if err != nil {
		t.Fatal(err)
	}
	orderID = checkout.Order.PublicID
	if checkout.Order.TotalMinor != 8000 || len(checkout.Order.Items) != 1 || checkout.Order.Items[0].MeetingPackageID != packageID || !checkout.Order.CanPay {
		t.Fatalf("meeting package checkout=%#v", checkout.Order)
	}

	submitted, err := repository.SubmitOfflinePayment(ctx, buyerID, orderID, newKey(), OfflinePaymentSubmit{PaymentAccountID: paymentAccountID, ReferenceNumber: "PAY-MEETING-" + suffix, PaidAt: time.Now().UTC().Format(time.RFC3339Nano)}, "fr")
	if err != nil || submitted.OfflinePayment == nil || submitted.Status != "processing" {
		t.Fatalf("meeting package payment=%#v err=%v", submitted, err)
	}
	paymentID = submitted.OfflinePayment.PublicID
	approved, err := repository.ReviewOfflinePayment(ctx, adminID, paymentID, newKey(), OfflinePaymentReview{Decision: "approve"})
	if err != nil || approved.Status != "approved" {
		t.Fatalf("meeting package approval=%#v err=%v", approved, err)
	}

	var saleRows, packageSaleRows, sessionRows, wrongExpiry int
	if err := pool.QueryRow(ctx, `SELECT
(SELECT count(*)::int FROM commerce.sales WHERE order_id=$1::uuid AND meeting_package_id=$2::uuid AND item_kind='meeting_package' AND status='active'),
(SELECT count(*)::int FROM learning.meeting_package_sales WHERE learner_id=$3::uuid AND meeting_package_id=$2::uuid AND paid_amount_minor=8000),
(SELECT count(*)::int FROM learning.meeting_package_sessions session JOIN learning.meeting_package_sales package_sale ON package_sale.id=session.meeting_package_sale_id WHERE package_sale.learner_id=$3::uuid AND package_sale.meeting_package_id=$2::uuid),
(SELECT count(*)::int FROM learning.meeting_package_sales WHERE learner_id=$3::uuid AND meeting_package_id=$2::uuid AND (expires_at<CURRENT_TIMESTAMP+INTERVAL '59 days' OR expires_at>CURRENT_TIMESTAMP+INTERVAL '63 days'))`, orderID, packageID, buyerID).Scan(&saleRows, &packageSaleRows, &sessionRows, &wrongExpiry); err != nil {
		t.Fatal(err)
	}
	if saleRows != 1 || packageSaleRows != 1 || sessionRows != 3 || wrongExpiry != 0 {
		t.Fatalf("meeting access sale=%d package_sale=%d sessions=%d wrong_expiry=%d", saleRows, packageSaleRows, sessionRows, wrongExpiry)
	}
	purchases, err := repository.ListPurchases(ctx, PurchaseQuery{AccountID: buyerID, Status: "active", Locale: "fr", Page: 1, PerPage: 12})
	if err != nil || purchases.Total != 1 || len(purchases.Items) != 1 || purchases.Items[0].MeetingPackageID != packageID || purchases.Items[0].MeetingPackageTitle != "Accompagnement carrière QA" {
		t.Fatalf("meeting package purchases=%#v err=%v", purchases, err)
	}

	refundedAt := time.Now().UTC().Format(time.RFC3339Nano)
	refund, err := repository.RefundOfflinePayment(ctx, adminID, paymentID, newKey(), OfflineRefundCreate{ReferenceNumber: "REF-MEETING-" + suffix, Reason: "Remboursement forfait QA", RefundedAt: refundedAt})
	if err != nil || refund.Status != "completed" || refund.AmountMinor != 8000 {
		t.Fatalf("meeting package refund=%#v err=%v", refund, err)
	}
	var refundedSales, canceledSessions int
	if err := pool.QueryRow(ctx, `SELECT
(SELECT count(*)::int FROM commerce.sales WHERE order_id=$1::uuid AND meeting_package_id=$2::uuid AND status='refunded'),
(SELECT count(*)::int FROM learning.meeting_package_sessions session JOIN learning.meeting_package_sales package_sale ON package_sale.id=session.meeting_package_sale_id WHERE package_sale.learner_id=$3::uuid AND package_sale.meeting_package_id=$2::uuid AND session.status='canceled')`, orderID, packageID, buyerID).Scan(&refundedSales, &canceledSessions); err != nil {
		t.Fatal(err)
	}
	if refundedSales != 1 || canceledSessions != 3 {
		t.Fatalf("meeting refund sales=%d canceled_sessions=%d", refundedSales, canceledSessions)
	}
	if _, err := pool.Exec(ctx, `UPDATE learning.meeting_packages SET price_minor=0,discount_percent=NULL WHERE id=$1::uuid`, packageID); err != nil {
		t.Fatal(err)
	}
	acquisitionKey := newKey()
	acquired, err := repository.AcquireMeetingPackage(ctx, buyerID, packageID, acquisitionKey, "fr")
	if err != nil || acquired.Reused || acquired.SalePublicID == "" || acquired.SessionsURL == "" {
		t.Fatalf("free acquisition=%#v err=%v", acquired, err)
	}
	replayedAcquisition, err := repository.AcquireMeetingPackage(ctx, buyerID, packageID, acquisitionKey, "fr")
	if err != nil || !replayedAcquisition.Reused || replayedAcquisition.SalePublicID != acquired.SalePublicID {
		t.Fatalf("free acquisition replay=%#v err=%v", replayedAcquisition, err)
	}
	var freeSessions int
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM learning.meeting_package_sessions WHERE meeting_package_sale_id=$1::uuid`, acquired.SalePublicID).Scan(&freeSessions); err != nil || freeSessions != 3 {
		t.Fatalf("free acquisition sessions=%d err=%v", freeSessions, err)
	}
}
