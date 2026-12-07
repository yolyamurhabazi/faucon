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

func TestOfflinePaymentApprovalIsPrivateIdempotentAndGrantsAccessOnce(t *testing.T) {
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
	defer pool.Close()

	adminID, instructorID, learnerID, outsiderID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	actors := []string{adminID, instructorID, learnerID, outsiderID}
	accountKey, checkoutKey, submitKey, reviewKey := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	suffix := fmt.Sprint(time.Now().UnixNano())
	legacyID := -time.Now().UnixNano()
	reference := "QA-PRIVATE-" + suffix
	var courseID, orderID, paymentAccountID, paymentID string
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.audit_events WHERE actor_public_id=ANY($1::uuid[])`, actors)
		if paymentID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE aggregate_type='offline_payment_request' AND aggregate_id=$1`, paymentID)
		}
		if paymentAccountID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE aggregate_type='offline_payment_account' AND aggregate_id=$1`, paymentAccountID)
		}
		if orderID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE aggregate_type='commerce_order' AND aggregate_id=$1`, orderID)
			ledgerTx, err := pool.Begin(context.Background())
			if err == nil {
				_, _ = ledgerTx.Exec(context.Background(), `SET LOCAL lms.allow_ledger_maintenance='true'`)
				_, _ = ledgerTx.Exec(context.Background(), `DELETE FROM platform.outbox_events WHERE (aggregate_type='commerce_ledger_transaction' AND aggregate_id IN (SELECT id::text FROM commerce.ledger_transactions WHERE (source_type='commerce_order' AND source_id=$1::uuid) OR safe_metadata->>'order_public_id'=$1::text)) OR (aggregate_type='commerce_refund' AND aggregate_id IN (SELECT id::text FROM commerce.refunds WHERE order_id=$1::uuid))`, orderID)
				_, _ = ledgerTx.Exec(context.Background(), `DELETE FROM commerce.sales WHERE order_id=$1::uuid`, orderID)
				_, _ = ledgerTx.Exec(context.Background(), `DELETE FROM commerce.ledger_entries WHERE transaction_id IN (SELECT id FROM commerce.ledger_transactions WHERE (source_type='commerce_order' AND source_id=$1::uuid) OR safe_metadata->>'order_public_id'=$1::text)`, orderID)
				_, _ = ledgerTx.Exec(context.Background(), `DELETE FROM commerce.refunds WHERE order_id=$1::uuid`, orderID)
				_, _ = ledgerTx.Exec(context.Background(), `DELETE FROM commerce.ledger_transactions WHERE (source_type='commerce_order' AND source_id=$1::uuid) OR safe_metadata->>'order_public_id'=$1::text`, orderID)
				_, _ = ledgerTx.Exec(context.Background(), `DELETE FROM commerce.ledger_accounts account WHERE NOT EXISTS(SELECT 1 FROM commerce.ledger_entries entry WHERE entry.ledger_account_id=account.id) AND (account.owner_account_id=ANY($1::uuid[]) OR account.purpose='offline_clearing')`, actors)
				_ = ledgerTx.Commit(context.Background())
			}
			_, _ = pool.Exec(context.Background(), `DELETE FROM commerce.offline_payment_requests WHERE order_id=$1::uuid`, orderID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM commerce.payment_attempts WHERE order_id=$1::uuid`, orderID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM commerce.order_items WHERE order_id=$1::uuid`, orderID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM commerce.orders WHERE id=$1::uuid`, orderID)
		}
		_, _ = pool.Exec(context.Background(), `DELETE FROM platform.idempotency_keys WHERE owner_public_id=ANY($1::uuid[])`, actors)
		if courseID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM commerce.cart_items WHERE course_id=$1::uuid`, courseID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.enrollments WHERE course_id=$1::uuid`, courseID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.course_translations WHERE course_id=$1::uuid`, courseID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM learning.courses WHERE id=$1::uuid`, courseID)
		}
		if paymentAccountID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM commerce.offline_payment_account_translations WHERE account_id=$1::uuid`, paymentAccountID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM commerce.offline_payment_accounts WHERE id=$1::uuid`, paymentAccountID)
		}
		_, _ = pool.Exec(context.Background(), `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, actors)
	}()

	if _, err := pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
($1::uuid,$2,'Admin paiement QA','active',true),($3::uuid,$4,'Formateur paiement QA','active',true),
($5::uuid,$6,'Apprenant paiement QA','active',true),($7::uuid,$8,'Visiteur paiement QA','active',true)`,
		adminID, "payment-admin-"+suffix+"@example.test", instructorID, "payment-instructor-"+suffix+"@example.test",
		learnerID, "payment-learner-"+suffix+"@example.test", outsiderID, "payment-outsider-"+suffix+"@example.test"); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO learning.courses(legacy_id,creator_id,teacher_id,slug,type,status,duration_minutes,price_minor,currency,created_at,updated_at) VALUES($1,$2::uuid,$2::uuid,$3,'course','active',90,12500,'USD',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP) RETURNING id::text`, legacyID, instructorID, "qa-offline-payment-"+suffix).Scan(&courseID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO learning.course_translations(legacy_id,course_id,locale,title) VALUES($1,$2::uuid,'fr',$3)`, legacyID, courseID, "Cours paiement hors ligne "+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO commerce.cart_items(account_id,course_id) VALUES($1::uuid,$2::uuid)`, learnerID, courseID); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool)
	account, err := repository.CreateOfflinePaymentAccount(ctx, adminID, accountKey, OfflinePaymentAccountCreate{
		Locale: "fr", Title: "Banque QA", Instructions: "Transférez le montant exact.", Currency: "USD",
		AccountDetails: map[string]string{"Compte": "QA-001", "Bénéficiaire": "LMS QA"},
	})
	if err != nil || account.PublicID == "" || account.Status != "active" || account.AccountDetails["Compte"] != "QA-001" {
		t.Fatalf("payment account=%#v err=%v", account, err)
	}
	paymentAccountID = account.PublicID

	checkout, err := repository.CreateOrder(ctx, learnerID, checkoutKey, CheckoutInput{Currency: "USD"}, "fr")
	if err != nil {
		t.Fatal(err)
	}
	orderID = checkout.Order.PublicID
	if !checkout.Order.CanPay || len(checkout.Order.PaymentMethods) != 1 || checkout.Order.PaymentMethods[0].AccountID != paymentAccountID {
		t.Fatalf("offline method not exposed: %#v", checkout.Order)
	}

	input := OfflinePaymentSubmit{PaymentAccountID: paymentAccountID, ReferenceNumber: reference, PaidAt: time.Now().UTC().Format(time.RFC3339Nano)}
	submitted, err := repository.SubmitOfflinePayment(ctx, learnerID, orderID, submitKey, input, "fr")
	if err != nil || submitted.Status != "processing" || submitted.OfflinePayment == nil || submitted.OfflinePayment.Status != "submitted" {
		t.Fatalf("submitted order=%#v err=%v", submitted, err)
	}
	paymentID = submitted.OfflinePayment.PublicID
	replayed, err := repository.SubmitOfflinePayment(ctx, learnerID, orderID, submitKey, input, "fr")
	if err != nil || replayed.OfflinePayment == nil || replayed.OfflinePayment.PublicID != paymentID {
		t.Fatalf("submit replay=%#v err=%v", replayed, err)
	}
	divergent := input
	divergent.ReferenceNumber = reference + "-DIFFERENT"
	if _, err := repository.SubmitOfflinePayment(ctx, learnerID, orderID, submitKey, divergent, "fr"); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected idempotency conflict, got %v", err)
	}
	if _, err := repository.GetOrder(ctx, outsiderID, orderID, "fr"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("order ownership leaked: %v", err)
	}

	var cartItems, enrollments int
	_ = pool.QueryRow(ctx, `SELECT count(*)::int FROM commerce.cart_items WHERE account_id=$1::uuid AND course_id=$2::uuid`, learnerID, courseID).Scan(&cartItems)
	_ = pool.QueryRow(ctx, `SELECT count(*)::int FROM learning.enrollments WHERE account_id=$1::uuid AND course_id=$2::uuid`, learnerID, courseID).Scan(&enrollments)
	if cartItems != 0 || enrollments != 0 {
		t.Fatalf("submit side effects cart=%d enrollments=%d", cartItems, enrollments)
	}
	var privateLeak int
	_ = pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM platform.audit_events WHERE actor_public_id=ANY($1::uuid[]) AND changes::text LIKE '%'||$2||'%')+
		(SELECT count(*) FROM platform.outbox_events WHERE (aggregate_id=$3 OR aggregate_id=$4) AND (payload::text LIKE '%'||$2||'%' OR metadata::text LIKE '%'||$2||'%'))`, actors, reference, paymentID, orderID).Scan(&privateLeak)
	if privateLeak != 0 {
		t.Fatalf("private payment reference leaked into audit/outbox: %d", privateLeak)
	}
	queue, err := repository.ListOfflinePayments(ctx, OfflinePaymentQuery{Status: "submitted", Search: checkout.Order.Reference, Locale: "fr", Page: 1, PerPage: 20})
	if err != nil || queue.Total != 1 || len(queue.Items) != 1 || queue.Items[0].ReferenceNumber != reference || queue.Items[0].PaymentAccount != "Banque QA" {
		t.Fatalf("admin queue=%#v err=%v", queue, err)
	}

	approved, err := repository.ReviewOfflinePayment(ctx, adminID, paymentID, reviewKey, OfflinePaymentReview{Decision: "approve"})
	if err != nil || approved.Status != "approved" {
		t.Fatalf("approved=%#v err=%v", approved, err)
	}
	reviewReplay, err := repository.ReviewOfflinePayment(ctx, adminID, paymentID, reviewKey, OfflinePaymentReview{Decision: "approve"})
	if err != nil || reviewReplay.Status != "approved" {
		t.Fatalf("review replay=%#v err=%v", reviewReplay, err)
	}
	if _, err := repository.ReviewOfflinePayment(ctx, adminID, paymentID, uuid.NewString(), OfflinePaymentReview{Decision: "approve"}); !errors.Is(err, ErrPaymentState) {
		t.Fatalf("second review should conflict, got %v", err)
	}

	var orderStatus, attemptStatus string
	var salesCount int64
	_ = pool.QueryRow(ctx, `SELECT status FROM commerce.orders WHERE id=$1::uuid`, orderID).Scan(&orderStatus)
	_ = pool.QueryRow(ctx, `SELECT status FROM commerce.payment_attempts WHERE order_id=$1::uuid`, orderID).Scan(&attemptStatus)
	_ = pool.QueryRow(ctx, `SELECT count(*)::int FROM learning.enrollments WHERE account_id=$1::uuid AND course_id=$2::uuid AND source_kind='purchase' AND status='active'`, learnerID, courseID).Scan(&enrollments)
	_ = pool.QueryRow(ctx, `SELECT sales_count FROM learning.courses WHERE id=$1::uuid`, courseID).Scan(&salesCount)
	if orderStatus != "paid" || attemptStatus != "captured" || enrollments != 1 || salesCount != 1 {
		t.Fatalf("approval state order=%s attempt=%s enrollments=%d sales=%d", orderStatus, attemptStatus, enrollments, salesCount)
	}
	var ledgerStatus string
	var saleRows, entryRows int
	var debitMinor, creditMinor int64
	if err := pool.QueryRow(ctx, `SELECT transaction_value.status,
       (SELECT count(*)::int FROM commerce.sales sale WHERE sale.order_id=$1::uuid),
       count(entry.id)::int,
       COALESCE(sum(entry.amount_minor) FILTER(WHERE entry.side='debit'),0)::bigint,
       COALESCE(sum(entry.amount_minor) FILTER(WHERE entry.side='credit'),0)::bigint
FROM commerce.ledger_transactions transaction_value
JOIN commerce.ledger_entries entry ON entry.transaction_id=transaction_value.id
WHERE transaction_value.source_type='commerce_order' AND transaction_value.source_id=$1::uuid AND transaction_value.event_type='payment_captured'
GROUP BY transaction_value.id,transaction_value.status`, orderID).Scan(&ledgerStatus, &saleRows, &entryRows, &debitMinor, &creditMinor); err != nil {
		t.Fatal(err)
	}
	if ledgerStatus != "posted" || saleRows != 1 || entryRows != 2 || debitMinor != 12500 || creditMinor != 12500 {
		t.Fatalf("ledger state status=%s sales=%d entries=%d debit=%d credit=%d", ledgerStatus, saleRows, entryRows, debitMinor, creditMinor)
	}
	if _, err := pool.Exec(ctx, `UPDATE commerce.ledger_entries SET amount_minor=amount_minor+1 WHERE transaction_id=(SELECT id FROM commerce.ledger_transactions WHERE source_type='commerce_order' AND source_id=$1::uuid)`, orderID); err == nil {
		t.Fatal("posted ledger entry unexpectedly mutated")
	}
	var saleRowsAfterReplay, transactionRowsAfterReplay int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*)::int FROM commerce.sales WHERE order_id=$1::uuid),(SELECT count(*)::int FROM commerce.ledger_transactions WHERE source_type='commerce_order' AND source_id=$1::uuid)`, orderID).Scan(&saleRowsAfterReplay, &transactionRowsAfterReplay); err != nil {
		t.Fatal(err)
	}
	if saleRowsAfterReplay != 1 || transactionRowsAfterReplay != 1 {
		t.Fatalf("financial replay duplicated rows sales=%d transactions=%d", saleRowsAfterReplay, transactionRowsAfterReplay)
	}
	purchases, err := repository.ListPurchases(ctx, PurchaseQuery{AccountID: learnerID, Status: "active", Locale: "fr", Page: 1, PerPage: 12})
	if err != nil || purchases.Total != 1 || len(purchases.Items) != 1 || purchases.Items[0].TotalMinor != 12500 || purchases.Items[0].CourseTitle != "Cours paiement hors ligne "+suffix || purchases.Items[0].SellerName != "Formateur paiement QA" {
		t.Fatalf("purchase history=%#v err=%v", purchases, err)
	}
	transactions, err := repository.ListFinancialTransactions(ctx, FinancialTransactionQuery{Currency: "USD", EventType: "payment_captured", Search: checkout.Order.Reference, Page: 1, PerPage: 20})
	if err != nil || transactions.Total != 1 || len(transactions.Items) != 1 || transactions.Items[0].AmountMinor != 12500 || len(transactions.Items[0].Entries) != 2 || transactions.Items[0].OrderReference != checkout.Order.Reference {
		t.Fatalf("financial transactions=%#v err=%v", transactions, err)
	}

	refundKey, refundReference := uuid.NewString(), "RF-PRIVATE-"+suffix
	refundAt := time.Now().UTC().Format(time.RFC3339Nano)
	refunded, err := repository.RefundOfflinePayment(ctx, adminID, paymentID, refundKey, OfflineRefundCreate{ReferenceNumber: refundReference, Reason: "Remboursement QA confirmé", RefundedAt: refundAt})
	if err != nil || refunded.Status != "completed" || refunded.AmountMinor != 12500 || refunded.TransactionID == "" {
		t.Fatalf("refund=%#v err=%v", refunded, err)
	}
	refundReplay, err := repository.RefundOfflinePayment(ctx, adminID, paymentID, refundKey, OfflineRefundCreate{ReferenceNumber: refundReference, Reason: "Remboursement QA confirmé", RefundedAt: refundAt})
	if err != nil || refundReplay.PublicID != refunded.PublicID {
		t.Fatalf("refund replay=%#v err=%v", refundReplay, err)
	}
	if _, err := repository.RefundOfflinePayment(ctx, adminID, paymentID, uuid.NewString(), OfflineRefundCreate{ReferenceNumber: refundReference + "-SECOND", Reason: "Deuxième remboursement interdit", RefundedAt: refundAt}); !errors.Is(err, ErrPaymentState) {
		t.Fatalf("second refund should conflict, got %v", err)
	}
	var refundedOrderStatus, refundedAttemptStatus, refundedSaleStatus, refundedEnrollmentStatus string
	var refundedSalesCount int64
	var refundRows, ledgerRows int
	var reversalDebit, reversalCredit int64
	if err := pool.QueryRow(ctx, `SELECT
 (SELECT status FROM commerce.orders WHERE id=$1::uuid),
 (SELECT status FROM commerce.payment_attempts WHERE order_id=$1::uuid),
 (SELECT status FROM commerce.sales WHERE order_id=$1::uuid),
 (SELECT status FROM learning.enrollments WHERE account_id=$2::uuid AND course_id=$3::uuid AND source_kind='purchase'),
 (SELECT sales_count FROM learning.courses WHERE id=$3::uuid),
 (SELECT count(*)::int FROM commerce.refunds WHERE order_id=$1::uuid),
 (SELECT count(*)::int FROM commerce.ledger_transactions WHERE (source_type='commerce_order' AND source_id=$1::uuid) OR safe_metadata->>'order_public_id'=$1::text),
 (SELECT COALESCE(sum(amount_minor) FILTER(WHERE side='debit'),0)::bigint FROM commerce.ledger_entries WHERE transaction_id=$4::uuid),
 (SELECT COALESCE(sum(amount_minor) FILTER(WHERE side='credit'),0)::bigint FROM commerce.ledger_entries WHERE transaction_id=$4::uuid)`, orderID, learnerID, courseID, refunded.TransactionID).Scan(&refundedOrderStatus, &refundedAttemptStatus, &refundedSaleStatus, &refundedEnrollmentStatus, &refundedSalesCount, &refundRows, &ledgerRows, &reversalDebit, &reversalCredit); err != nil {
		t.Fatal(err)
	}
	if refundedOrderStatus != "refunded" || refundedAttemptStatus != "refunded" || refundedSaleStatus != "refunded" || refundedEnrollmentStatus != "revoked" || refundedSalesCount != 0 || refundRows != 1 || ledgerRows != 2 || reversalDebit != 12500 || reversalCredit != 12500 {
		t.Fatalf("refund state order=%s attempt=%s sale=%s enrollment=%s sales_count=%d refunds=%d ledger=%d debit=%d credit=%d", refundedOrderStatus, refundedAttemptStatus, refundedSaleStatus, refundedEnrollmentStatus, refundedSalesCount, refundRows, ledgerRows, reversalDebit, reversalCredit)
	}
	var refundPrivateLeak int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM platform.audit_events WHERE actor_public_id=ANY($1::uuid[]) AND changes::text LIKE '%'||$2||'%')+(SELECT count(*) FROM platform.outbox_events WHERE payload::text LIKE '%'||$2||'%' OR metadata::text LIKE '%'||$2||'%')`, actors, refundReference).Scan(&refundPrivateLeak); err != nil {
		t.Fatal(err)
	}
	if refundPrivateLeak != 0 {
		t.Fatalf("private refund reference leaked into audit/outbox: %d", refundPrivateLeak)
	}
	refundedPurchases, err := repository.ListPurchases(ctx, PurchaseQuery{AccountID: learnerID, Status: "refunded", Locale: "fr", Page: 1, PerPage: 12})
	if err != nil || refundedPurchases.Total != 1 || len(refundedPurchases.Items) != 1 || refundedPurchases.Items[0].RefundedAt == "" {
		t.Fatalf("refunded purchase history=%#v err=%v", refundedPurchases, err)
	}
	refundTransactions, err := repository.ListFinancialTransactions(ctx, FinancialTransactionQuery{Currency: "USD", EventType: "refund_completed", Search: checkout.Order.Reference, Page: 1, PerPage: 20})
	if err != nil || refundTransactions.Total != 1 || len(refundTransactions.Items) != 1 || refundTransactions.Items[0].ReversalOf == "" || refundTransactions.Items[0].AmountMinor != 12500 || len(refundTransactions.Items[0].Entries) != 2 {
		t.Fatalf("refund financial transactions=%#v err=%v", refundTransactions, err)
	}
}
