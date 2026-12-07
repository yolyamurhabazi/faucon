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

func TestPaymentReconciliationExplainsBothSidesAndIsImmutable(t *testing.T) {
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
	adminID := uuid.NewString()
	suffix := fmt.Sprint(time.Now().UnixNano())
	provider := "qa-reconcile-" + suffix
	orderIDs, attemptIDs := []string{}, []string{}
	t.Cleanup(func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.audit_events WHERE actor_public_id=$1::uuid`, adminID)
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.outbox_events WHERE aggregate_type='payment_reconciliation' AND aggregate_id IN (SELECT id::text FROM commerce.payment_reconciliation_runs WHERE created_by=$1::uuid)`, adminID)
		if reconciliationTx, beginErr := pool.Begin(cleanup); beginErr == nil {
			_, _ = reconciliationTx.Exec(cleanup, `SET LOCAL lms.allow_payment_reconciliation_maintenance='true'`)
			_, _ = reconciliationTx.Exec(cleanup, `DELETE FROM commerce.payment_reconciliation_lines WHERE run_id IN (SELECT id FROM commerce.payment_reconciliation_runs WHERE created_by=$1::uuid)`, adminID)
			_, _ = reconciliationTx.Exec(cleanup, `DELETE FROM commerce.payment_reconciliation_runs WHERE created_by=$1::uuid`, adminID)
			_ = reconciliationTx.Commit(cleanup)
		}
		_, _ = pool.Exec(cleanup, `DELETE FROM platform.idempotency_keys WHERE owner_public_id=$1::uuid`, adminID)
		if len(attemptIDs) > 0 {
			_, _ = pool.Exec(cleanup, `DELETE FROM commerce.payment_attempts WHERE id=ANY($1::uuid[])`, attemptIDs)
		}
		if len(orderIDs) > 0 {
			_, _ = pool.Exec(cleanup, `DELETE FROM commerce.orders WHERE id=ANY($1::uuid[])`, orderIDs)
		}
		_, _ = pool.Exec(cleanup, `DELETE FROM identity.accounts WHERE id=$1::uuid`, adminID)
	})
	if _, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES($1::uuid,$2,'Admin rapprochement QA','active',true)`, adminID, "reconciliation-"+suffix+"@example.test"); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	insertAttempt := func(reference, status string, amount int64, currency string) {
		orderID, attemptID := uuid.NewString(), uuid.NewString()
		orderIDs = append(orderIDs, orderID)
		attemptIDs = append(attemptIDs, attemptID)
		paidAt := "NULL"
		orderStatus := status
		if status == "captured" {
			orderStatus = "paid"
			paidAt = "CURRENT_TIMESTAMP"
		} else if status == "refunded" {
			orderStatus = "refunded"
		} else if status == "failed" {
			orderStatus = "failed"
		} else {
			orderStatus = "cancelled"
		}
		query := fmt.Sprintf(`INSERT INTO commerce.orders(id,account_id,status,currency,subtotal_minor,discount_minor,tax_minor,total_minor,cart_fingerprint,expires_at,paid_at,cancelled_at,created_at,updated_at) VALUES($1::uuid,$2::uuid,$3::varchar,$4::char(3),$5::bigint,0,0,$5::bigint,$6::char(64),CURRENT_TIMESTAMP+INTERVAL '1 hour',%s,CASE WHEN $3::varchar='cancelled' THEN CURRENT_TIMESTAMP ELSE NULL END,$7::timestamptz,$7::timestamptz)`, paidAt)
		if _, err = pool.Exec(ctx, query, orderID, adminID, orderStatus, currency, amount, hashHex([]byte(orderID)), now); err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, `INSERT INTO commerce.payment_attempts(id,order_id,provider,provider_reference,status,amount_minor,currency,idempotency_key,captured_at,updated_at,created_at) VALUES($1::uuid,$2::uuid,$3::varchar,$4::varchar,$5::varchar,$6::bigint,$7::char(3),$8::uuid,CASE WHEN $5::varchar='captured' THEN CURRENT_TIMESTAMP ELSE NULL END,$9::timestamptz,$9::timestamptz)`, attemptID, orderID, provider, reference, status, amount, currency, uuid.NewString(), now); err != nil {
			t.Fatal(err)
		}
	}
	insertAttempt("ref-match", "captured", 100, "USD")
	insertAttempt("ref-amount", "captured", 400, "USD")
	insertAttempt("ref-internal-only", "captured", 200, "USD")
	insertAttempt("ref-currency", "captured", 50, "EUR")
	input := PaymentReconciliationInput{Provider: provider, StatementReference: "statement-" + suffix, PeriodStart: now.Add(-time.Hour).Format(time.RFC3339), PeriodEnd: now.Add(time.Hour).Format(time.RFC3339), Currency: "USD", Records: []PaymentStatementRecord{
		{ProviderReference: "ref-match", Status: "captured", AmountMinor: 100, Currency: "USD"},
		{ProviderReference: "ref-amount", Status: "captured", AmountMinor: 401, Currency: "USD"},
		{ProviderReference: "ref-provider-only", Status: "captured", AmountMinor: 300, Currency: "USD"},
		{ProviderReference: "ref-currency", Status: "captured", AmountMinor: 50, Currency: "USD"},
	}}
	repository := NewPostgresRepository(pool)
	key := uuid.NewString()
	created, err := repository.CreatePaymentReconciliation(ctx, adminID, key, input)
	if err != nil {
		t.Fatal(err)
	}
	if created.Status != "review_required" || created.StatementCount != 4 || created.InternalCount != 4 || created.MatchedCount != 1 || created.DiscrepancyCount != 4 || created.StatementTotalMinor != 851 || created.InternalTotalMinor != 700 || len(created.Lines) != 5 {
		t.Fatalf("unexpected reconciliation %#v", created)
	}
	replayed, err := repository.CreatePaymentReconciliation(ctx, adminID, key, input)
	if err != nil || replayed.PublicID != created.PublicID {
		t.Fatalf("replay=%#v err=%v", replayed, err)
	}
	if _, err = repository.CreatePaymentReconciliation(ctx, adminID, uuid.NewString(), input); !errors.Is(err, ErrReconciliationReference) {
		t.Fatalf("duplicate statement=%v", err)
	}
	detail, err := repository.GetPaymentReconciliation(ctx, created.PublicID)
	if err != nil || len(detail.Lines) != 5 {
		t.Fatalf("detail=%#v err=%v", detail, err)
	}
	results := map[string]int{}
	for _, line := range detail.Lines {
		results[line.Result]++
	}
	if results["matched"] != 1 || results["amount_mismatch"] != 1 || results["currency_mismatch"] != 1 || results["missing_internal"] != 1 || results["missing_provider"] != 1 {
		t.Fatalf("line results=%#v", results)
	}
	page, err := repository.ListPaymentReconciliations(ctx, PaymentReconciliationQuery{Provider: provider, Status: "review_required", Page: 1, PerPage: 20})
	if err != nil || page.Total != 1 || len(page.Items) != 1 {
		t.Fatalf("page=%#v err=%v", page, err)
	}
	if _, err = pool.Exec(ctx, `UPDATE commerce.payment_reconciliation_runs SET status='balanced' WHERE id=$1::uuid`, created.PublicID); err == nil {
		t.Fatal("reconciliation snapshot unexpectedly mutable")
	}
}
