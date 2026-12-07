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

func TestOnlinePaymentCaptureIsSignedIdempotentAndAtomic(t *testing.T) {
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

	instructorID, learnerID, outsiderID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	actors := []string{instructorID, learnerID, outsiderID}
	suffix := fmt.Sprint(time.Now().UnixNano())
	provider := "qa-hosted-" + suffix
	legacyID := -time.Now().UnixNano()
	var courseID, orderID, providerReference string

	t.Cleanup(func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.audit_events WHERE actor_public_id=ANY($1::uuid[])`, actors)
		if orderID != "" {
			_, _ = pool.Exec(cleanup, `DELETE FROM platform.outbox_events WHERE (aggregate_type='commerce_order' AND aggregate_id=$1) OR aggregate_id IN (SELECT id::text FROM commerce.ledger_transactions WHERE source_type='commerce_order' AND source_id=$1::uuid)`, orderID)
			ledgerTx, beginErr := pool.Begin(cleanup)
			if beginErr == nil {
				_, _ = ledgerTx.Exec(cleanup, `SET LOCAL lms.allow_ledger_maintenance='true'`)
				_, _ = ledgerTx.Exec(cleanup, `DELETE FROM commerce.sales WHERE order_id=$1::uuid`, orderID)
				_, _ = ledgerTx.Exec(cleanup, `DELETE FROM commerce.ledger_entries WHERE transaction_id IN (SELECT id FROM commerce.ledger_transactions WHERE source_type='commerce_order' AND source_id=$1::uuid)`, orderID)
				_, _ = ledgerTx.Exec(cleanup, `DELETE FROM commerce.ledger_transactions WHERE source_type='commerce_order' AND source_id=$1::uuid`, orderID)
				_, _ = ledgerTx.Exec(cleanup, `DELETE FROM commerce.ledger_accounts account WHERE NOT EXISTS(SELECT 1 FROM commerce.ledger_entries entry WHERE entry.ledger_account_id=account.id) AND (account.owner_account_id=ANY($1::uuid[]) OR account.purpose='provider_clearing')`, actors)
				_ = ledgerTx.Commit(cleanup)
			}
			_, _ = pool.Exec(cleanup, `DELETE FROM commerce.payment_webhook_events WHERE provider=$1`, provider)
			_, _ = pool.Exec(cleanup, `DELETE FROM commerce.payment_attempts WHERE order_id=$1::uuid`, orderID)
			_, _ = pool.Exec(cleanup, `DELETE FROM commerce.order_items WHERE order_id=$1::uuid`, orderID)
			_, _ = pool.Exec(cleanup, `DELETE FROM commerce.orders WHERE id=$1::uuid`, orderID)
		}
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.idempotency_keys WHERE owner_public_id=ANY($1::uuid[])`, actors)
		if courseID != "" {
			_, _ = pool.Exec(cleanup, `DELETE FROM commerce.cart_items WHERE course_id=$1::uuid`, courseID)
			_, _ = pool.Exec(cleanup, `DELETE FROM learning.enrollments WHERE course_id=$1::uuid`, courseID)
			_, _ = pool.Exec(cleanup, `DELETE FROM learning.course_translations WHERE course_id=$1::uuid`, courseID)
			_, _ = pool.Exec(cleanup, `DELETE FROM learning.courses WHERE id=$1::uuid`, courseID)
		}
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, actors)
	})

	if _, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
($1::uuid,$2,'Formateur paiement web QA','active',true),
($3::uuid,$4,'Apprenant paiement web QA','active',true),
($5::uuid,$6,'Visiteur paiement web QA','active',true)`,
		instructorID, "online-instructor-"+suffix+"@example.test",
		learnerID, "online-learner-"+suffix+"@example.test",
		outsiderID, "online-outsider-"+suffix+"@example.test"); err != nil {
		t.Fatal(err)
	}
	if err = pool.QueryRow(ctx, `INSERT INTO learning.courses(legacy_id,creator_id,teacher_id,slug,type,status,duration_minutes,price_minor,currency,created_at,updated_at) VALUES($1,$2::uuid,$2::uuid,$3,'course','active',75,18900,'USD',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP) RETURNING id::text`, legacyID, instructorID, "qa-online-payment-"+suffix).Scan(&courseID); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO learning.course_translations(legacy_id,course_id,locale,title) VALUES($1,$2::uuid,'fr',$3)`, legacyID, courseID, "Cours paiement web "+suffix); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO commerce.cart_items(account_id,course_id) VALUES($1::uuid,$2::uuid)`, learnerID, courseID); err != nil {
		t.Fatal(err)
	}

	repository := NewPostgresRepository(pool)
	checkout, err := repository.CreateOrder(ctx, learnerID, uuid.NewString(), CheckoutInput{Currency: "USD"}, "fr")
	if err != nil {
		t.Fatal(err)
	}
	orderID = checkout.Order.PublicID
	service := NewOnlinePaymentService(pool, provider, "https://pay.example.test/checkout", "http://localhost:3000", "qa-webhook-secret-with-at-least-32-characters")
	if !service.Enabled() {
		t.Fatal("online payment service should be enabled")
	}
	if _, err = service.Initiate(ctx, outsiderID, orderID, uuid.NewString()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("order ownership leaked: %v", err)
	}
	requestID := uuid.NewString()
	initiated, err := service.Initiate(ctx, learnerID, orderID, requestID)
	if err != nil {
		t.Fatal(err)
	}
	providerReference = initiated.ProviderReference
	if initiated.Status != "redirected" || initiated.AttemptID == "" || initiated.OrderID != orderID || initiated.Provider != provider {
		t.Fatalf("unexpected initiation: %#v", initiated)
	}
	replayedInitiation, err := service.Initiate(ctx, learnerID, orderID, requestID)
	if err != nil || replayedInitiation.AttemptID != initiated.AttemptID || replayedInitiation.ProviderReference != providerReference {
		t.Fatalf("initiation replay=%#v err=%v", replayedInitiation, err)
	}

	mismatched := OnlinePaymentEvent{ProviderEventID: "evt-mismatch-" + suffix, ProviderReference: providerReference, EventType: "payment.captured", AmountMinor: 1, Currency: "USD"}
	if _, err = service.Process(ctx, mismatched, hashHex([]byte("mismatch")), hashHex([]byte("signature"))); !errors.Is(err, ErrPaymentState) {
		t.Fatalf("amount mismatch should be rejected, got %v", err)
	}
	if _, err = service.Process(ctx, mismatched, hashHex([]byte("mismatch")), hashHex([]byte("signature-replay"))); !errors.Is(err, ErrPaymentState) {
		t.Fatalf("failed event replay should remain rejected, got %v", err)
	}
	divergent := mismatched
	divergent.AmountMinor = 18900
	if _, err = service.Process(ctx, divergent, hashHex([]byte("divergent")), hashHex([]byte("signature"))); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("divergent event replay should conflict, got %v", err)
	}
	authorized := OnlinePaymentEvent{ProviderEventID: "evt-authorized-" + suffix, ProviderReference: providerReference, EventType: "payment.authorized", AmountMinor: 18900, Currency: "USD"}
	authorizedResult, err := service.Process(ctx, authorized, hashHex([]byte("authorized")), hashHex([]byte("signature")))
	if err != nil || authorizedResult.Status != "authorized" {
		t.Fatalf("authorization=%#v err=%v", authorizedResult, err)
	}
	captured := OnlinePaymentEvent{ProviderEventID: "evt-captured-" + suffix, ProviderReference: providerReference, EventType: "payment.captured", AmountMinor: 18900, Currency: "USD"}
	capturedResult, err := service.Process(ctx, captured, hashHex([]byte("captured")), hashHex([]byte("signature")))
	if err != nil || capturedResult.Status != "captured" || capturedResult.Reused {
		t.Fatalf("capture=%#v err=%v", capturedResult, err)
	}
	duplicate, err := service.Process(ctx, captured, hashHex([]byte("captured")), hashHex([]byte("signature")))
	if err != nil || !duplicate.Reused || duplicate.Status != "captured" || duplicate.AttemptID != initiated.AttemptID {
		t.Fatalf("capture replay=%#v err=%v", duplicate, err)
	}

	var orderStatus, attemptStatus string
	var attempts, webhookEvents, failedWebhookEvents, enrollments, sales, ledgerTransactions, ledgerEntries int
	var debitMinor, creditMinor int64
	err = pool.QueryRow(ctx, `SELECT
	(SELECT status FROM commerce.orders WHERE id=$1::uuid),
	(SELECT status FROM commerce.payment_attempts WHERE id=$2::uuid),
	(SELECT count(*)::int FROM commerce.payment_attempts WHERE order_id=$1::uuid),
	(SELECT count(*)::int FROM commerce.payment_webhook_events WHERE provider=$3),
	(SELECT count(*)::int FROM commerce.payment_webhook_events WHERE provider=$3 AND processing_status='failed'),
	(SELECT count(*)::int FROM learning.enrollments WHERE account_id=$4::uuid AND course_id=$5::uuid AND status='active'),
	(SELECT count(*)::int FROM commerce.sales WHERE order_id=$1::uuid),
	(SELECT count(*)::int FROM commerce.ledger_transactions WHERE source_type='commerce_order' AND source_id=$1::uuid),
	(SELECT count(*)::int FROM commerce.ledger_entries WHERE transaction_id IN (SELECT id FROM commerce.ledger_transactions WHERE source_type='commerce_order' AND source_id=$1::uuid)),
	(SELECT COALESCE(sum(amount_minor) FILTER(WHERE side='debit'),0)::bigint FROM commerce.ledger_entries WHERE transaction_id IN (SELECT id FROM commerce.ledger_transactions WHERE source_type='commerce_order' AND source_id=$1::uuid)),
	(SELECT COALESCE(sum(amount_minor) FILTER(WHERE side='credit'),0)::bigint FROM commerce.ledger_entries WHERE transaction_id IN (SELECT id FROM commerce.ledger_transactions WHERE source_type='commerce_order' AND source_id=$1::uuid))`, orderID, initiated.AttemptID, provider, learnerID, courseID).Scan(&orderStatus, &attemptStatus, &attempts, &webhookEvents, &failedWebhookEvents, &enrollments, &sales, &ledgerTransactions, &ledgerEntries, &debitMinor, &creditMinor)
	if err != nil {
		t.Fatal(err)
	}
	if orderStatus != "paid" || attemptStatus != "captured" || attempts != 1 || webhookEvents != 3 || failedWebhookEvents != 1 || enrollments != 1 || sales != 1 || ledgerTransactions != 1 || ledgerEntries != 2 || debitMinor != 18900 || creditMinor != 18900 {
		t.Fatalf("online payment state order=%s attempt=%s attempts=%d webhooks=%d failed_webhooks=%d enrollments=%d sales=%d ledger=%d entries=%d debit=%d credit=%d", orderStatus, attemptStatus, attempts, webhookEvents, failedWebhookEvents, enrollments, sales, ledgerTransactions, ledgerEntries, debitMinor, creditMinor)
	}
}
