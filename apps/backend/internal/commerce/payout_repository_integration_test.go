package commerce

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestSellerPayoutReservesBalancePostsLedgerAndProtectsProviderProof(t *testing.T) {
	databaseURL := os.Getenv("LMS_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("LMS_TEST_POSTGRES_URL is not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	suffix := fmt.Sprint(time.Now().UnixNano())
	adminID, sellerID, concurrentSellerID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	actors := []string{adminID, sellerID, concurrentSellerID}
	ledgerIDs, seedTransactionIDs := []string{}, []string{}
	provider := "qa_payout_" + suffix
	reference := "provider-transfer-" + suffix

	cleanup := func() {
		background := context.Background()
		_, _ = pool.Exec(background, `DELETE FROM platform.audit_events WHERE actor_public_id=ANY($1::uuid[])`, actors)
		_, _ = pool.Exec(background, `DELETE FROM platform.outbox_events WHERE (aggregate_type='seller_payout' AND aggregate_id IN (SELECT id::text FROM commerce.payout_requests WHERE seller_account_id=ANY($1::uuid[]))) OR (aggregate_type='commerce_ledger_transaction' AND aggregate_id IN (SELECT id::text FROM commerce.ledger_transactions WHERE source_type IN ('seller_payout','qa_payout_seed') AND (source_id IN (SELECT id FROM commerce.payout_requests WHERE seller_account_id=ANY($1::uuid[])) OR created_by=ANY($1::uuid[]))))`, actors)
		tx, beginErr := pool.Begin(background)
		if beginErr == nil {
			_, _ = tx.Exec(background, `SET LOCAL lms.allow_payout_maintenance='true'`)
			_, _ = tx.Exec(background, `SET LOCAL lms.allow_ledger_maintenance='true'`)
			_, _ = tx.Exec(background, `DELETE FROM commerce.ledger_entries WHERE transaction_id IN (SELECT id FROM commerce.ledger_transactions WHERE source_type='seller_payout' AND source_id IN (SELECT id FROM commerce.payout_requests WHERE seller_account_id=ANY($1::uuid[])))`, actors)
			_, _ = tx.Exec(background, `DELETE FROM commerce.payout_requests WHERE seller_account_id=ANY($1::uuid[])`, actors)
			_, _ = tx.Exec(background, `DELETE FROM commerce.ledger_entries WHERE transaction_id=ANY($1::uuid[])`, seedTransactionIDs)
			_, _ = tx.Exec(background, `DELETE FROM commerce.ledger_transactions WHERE (source_type='seller_payout' AND created_by=ANY($1::uuid[])) OR id=ANY($2::uuid[])`, actors, seedTransactionIDs)
			_, _ = tx.Exec(background, `DELETE FROM commerce.ledger_accounts WHERE id=ANY($1::uuid[]) OR (purpose='provider_clearing' AND account_key LIKE $2)`, ledgerIDs, "asset:payout:"+provider+":%")
			_ = tx.Commit(background)
		}
		_, _ = pool.Exec(background, `DELETE FROM platform.idempotency_keys WHERE owner_public_id=ANY($1::uuid[])`, actors)
		_, _ = pool.Exec(background, `DELETE FROM identity.accounts WHERE id=ANY($1::uuid[])`, actors)
	}
	defer cleanup()

	if _, err = pool.Exec(ctx, `INSERT INTO identity.accounts(id,email,display_name,status,contact_verified) VALUES
($1::uuid,$2,'Administrateur reversement QA','active',true),
($3::uuid,$4,'Vendeur reversement QA','active',true),
($5::uuid,$6,'Vendeur concurrence QA','active',true)`,
		adminID, "payout-admin-"+suffix+"@example.test", sellerID, "payout-seller-"+suffix+"@example.test", concurrentSellerID, "payout-concurrent-"+suffix+"@example.test"); err != nil {
		t.Fatal(err)
	}

	seedBalance := func(ownerID string, amount int64) string {
		payableID, clearingID, transactionID := uuid.NewString(), uuid.NewString(), uuid.NewString()
		ledgerIDs = append(ledgerIDs, payableID, clearingID)
		seedTransactionIDs = append(seedTransactionIDs, transactionID)
		if _, insertErr := pool.Exec(ctx, `INSERT INTO commerce.ledger_accounts(id,account_key,owner_account_id,account_type,purpose,currency) VALUES
($1::uuid,$2,$3::uuid,'liability','seller_payable','USD'),
($4::uuid,$5,NULL,'asset','offline_clearing','USD')`, payableID, "liability:seller:"+ownerID+":USD", ownerID, clearingID, "asset:qa-payout-seed:"+ownerID+":USD"); insertErr != nil {
			t.Fatal(insertErr)
		}
		if _, insertErr := pool.Exec(ctx, `INSERT INTO commerce.ledger_transactions(id,source_type,source_id,event_type,currency,status,created_by) VALUES($1::uuid,'qa_payout_seed',$2::uuid,'seller_credit','USD','draft',$2::uuid)`, transactionID, ownerID); insertErr != nil {
			t.Fatal(insertErr)
		}
		if _, insertErr := pool.Exec(ctx, `INSERT INTO commerce.ledger_entries(transaction_id,ledger_account_id,sequence,side,amount_minor,memo) VALUES
($1::uuid,$2::uuid,1,'debit',$4,'QA payout funding'),
($1::uuid,$3::uuid,2,'credit',$4,'QA seller payable')`, transactionID, clearingID, payableID, amount); insertErr != nil {
			t.Fatal(insertErr)
		}
		if _, insertErr := pool.Exec(ctx, `UPDATE commerce.ledger_transactions SET status='posted',posted_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, transactionID); insertErr != nil {
			t.Fatal(insertErr)
		}
		return payableID
	}
	sellerLedgerID := seedBalance(sellerID, 10000)
	seedBalance(concurrentSellerID, 10000)
	repository := NewPostgresRepository(pool)

	initial, err := repository.GetPayoutSummary(ctx, sellerID, "USD")
	if err != nil || initial.LedgerBalanceMinor != 10000 || initial.AvailableMinor != 10000 || initial.PendingMinor != 0 {
		t.Fatalf("initial summary=%#v err=%v", initial, err)
	}
	requestKey := uuid.NewString()
	requested, err := repository.CreatePayout(ctx, sellerID, requestKey, PayoutRequestInput{AmountMinor: 6000, Currency: "USD", DestinationLabel: "Compte bancaire vérifié •••• 7721"})
	if err != nil || requested.Status != "requested" || requested.AmountMinor != 6000 {
		t.Fatalf("requested=%#v err=%v", requested, err)
	}
	replayed, err := repository.CreatePayout(ctx, sellerID, requestKey, PayoutRequestInput{AmountMinor: 6000, Currency: "USD", DestinationLabel: "Compte bancaire vérifié •••• 7721"})
	if err != nil || replayed.PublicID != requested.PublicID {
		t.Fatalf("request replay=%#v err=%v", replayed, err)
	}
	reserved, err := repository.GetPayoutSummary(ctx, sellerID, "USD")
	if err != nil || reserved.PendingMinor != 6000 || reserved.AvailableMinor != 4000 {
		t.Fatalf("reserved summary=%#v err=%v", reserved, err)
	}
	if _, err = repository.CreatePayout(ctx, sellerID, uuid.NewString(), PayoutRequestInput{AmountMinor: 5000, Currency: "USD", DestinationLabel: "Compte secondaire"}); !errors.Is(err, ErrPayoutBalance) {
		t.Fatalf("over-reservation error=%v", err)
	}

	completedAt := time.Now().UTC().Truncate(time.Second).Format(time.RFC3339)
	completionKey := uuid.NewString()
	completed, err := repository.ReviewPayout(ctx, adminID, requested.PublicID, completionKey, PayoutDecision{Action: "complete", Provider: provider, ProviderReference: reference, CompletedAt: completedAt})
	if err != nil || completed.Status != "completed" || completed.ProviderReferenceLast4 != reference[len(reference)-4:] || completed.TransactionID == "" {
		t.Fatalf("completed=%#v err=%v", completed, err)
	}
	completionReplay, err := repository.ReviewPayout(ctx, adminID, requested.PublicID, completionKey, PayoutDecision{Action: "complete", Provider: provider, ProviderReference: reference, CompletedAt: completedAt})
	if err != nil || completionReplay.PublicID != completed.PublicID || completionReplay.TransactionID != completed.TransactionID {
		t.Fatalf("completion replay=%#v err=%v", completionReplay, err)
	}

	var entryCount int
	var debitTotal, creditTotal int64
	if err = pool.QueryRow(ctx, `SELECT count(*)::int,COALESCE(sum(amount_minor) FILTER(WHERE side='debit'),0)::bigint,COALESCE(sum(amount_minor) FILTER(WHERE side='credit'),0)::bigint FROM commerce.ledger_entries WHERE transaction_id=$1::uuid`, completed.TransactionID).Scan(&entryCount, &debitTotal, &creditTotal); err != nil || entryCount != 2 || debitTotal != 6000 || creditTotal != 6000 {
		t.Fatalf("ledger entries=%d debit=%d credit=%d err=%v", entryCount, debitTotal, creditTotal, err)
	}
	journal, err := repository.ListFinancialTransactions(ctx, FinancialTransactionQuery{Currency: "USD", EventType: "payout_completed", Search: completed.TransactionID, Page: 1, PerPage: 20})
	if err != nil || journal.Total != 1 || len(journal.Items) != 1 || journal.Items[0].PublicID != completed.TransactionID || journal.Items[0].AmountMinor != 6000 || len(journal.Items[0].Entries) != 2 {
		t.Fatalf("payout journal=%#v err=%v", journal, err)
	}
	settled, err := repository.GetPayoutSummary(ctx, sellerID, "USD")
	if err != nil || settled.LedgerBalanceMinor != 4000 || settled.PendingMinor != 0 || settled.CompletedMinor != 6000 || settled.AvailableMinor != 4000 {
		t.Fatalf("settled summary=%#v err=%v", settled, err)
	}

	duplicate, err := repository.CreatePayout(ctx, sellerID, uuid.NewString(), PayoutRequestInput{AmountMinor: 1000, Currency: "USD", DestinationLabel: "Mobile Money vérifié •••• 1190"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = repository.ReviewPayout(ctx, adminID, duplicate.PublicID, uuid.NewString(), PayoutDecision{Action: "complete", Provider: provider, ProviderReference: reference, CompletedAt: completedAt}); !errors.Is(err, ErrPayoutReference) {
		t.Fatalf("duplicate provider reference error=%v", err)
	}
	rejected, err := repository.ReviewPayout(ctx, adminID, duplicate.PublicID, uuid.NewString(), PayoutDecision{Action: "reject", Reason: "Référence externe déjà utilisée."})
	if err != nil || rejected.Status != "rejected" {
		t.Fatalf("rejected=%#v err=%v", rejected, err)
	}
	if _, err = repository.ReviewPayout(ctx, adminID, duplicate.PublicID, uuid.NewString(), PayoutDecision{Action: "reject", Reason: "Deuxième décision interdite."}); !errors.Is(err, ErrPayoutState) {
		t.Fatalf("second review error=%v", err)
	}

	var persistedHash, persistedLast4 string
	if err = pool.QueryRow(ctx, `SELECT provider_reference_hash,provider_reference_last4 FROM commerce.payout_requests WHERE id=$1::uuid`, completed.PublicID).Scan(&persistedHash, &persistedLast4); err != nil || len(persistedHash) != 64 || persistedLast4 != reference[len(reference)-4:] {
		t.Fatalf("provider proof hash=%q last4=%q err=%v", persistedHash, persistedLast4, err)
	}
	var leaked int
	if err = pool.QueryRow(ctx, `SELECT
(SELECT count(*) FROM platform.audit_events WHERE actor_public_id=ANY($1::uuid[]) AND (changes::text LIKE '%'||$2||'%' OR context::text LIKE '%'||$2||'%'))+
(SELECT count(*) FROM platform.outbox_events WHERE (payload::text LIKE '%'||$2||'%' OR metadata::text LIKE '%'||$2||'%'))`, actors, reference).Scan(&leaked); err != nil || leaked != 0 {
		t.Fatalf("raw provider reference leak count=%d err=%v", leaked, err)
	}
	if _, err = pool.Exec(ctx, `UPDATE commerce.payout_requests SET destination_label='mutated' WHERE id=$1::uuid`, completed.PublicID); err == nil {
		t.Fatal("completed payout evidence unexpectedly mutable")
	}

	var successes, balanceFailures int
	var lock sync.Mutex
	var wait sync.WaitGroup
	for range 2 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			_, concurrentErr := repository.CreatePayout(context.Background(), concurrentSellerID, uuid.NewString(), PayoutRequestInput{AmountMinor: 7000, Currency: "USD", DestinationLabel: "Compte concurrence vérifié"})
			lock.Lock()
			defer lock.Unlock()
			if concurrentErr == nil {
				successes++
			} else if errors.Is(concurrentErr, ErrPayoutBalance) {
				balanceFailures++
			} else if !strings.Contains(concurrentErr.Error(), "could not serialize") {
				t.Errorf("unexpected concurrent payout error: %v", concurrentErr)
			}
		}()
	}
	wait.Wait()
	if successes != 1 || balanceFailures != 1 {
		t.Fatalf("concurrent reservations successes=%d balance_failures=%d", successes, balanceFailures)
	}

	page, err := repository.ListPayouts(ctx, PayoutQuery{SellerID: sellerID, Currency: "USD", Page: 1, PerPage: 20})
	if err != nil || page.Total != 2 || len(page.Items) != 2 {
		t.Fatalf("seller payout page=%#v err=%v", page, err)
	}
	adminPage, err := repository.ListPayouts(ctx, PayoutQuery{Status: "completed", Search: "Vendeur reversement", Page: 1, PerPage: 20})
	if err != nil || adminPage.Total < 1 {
		t.Fatalf("admin payout page=%#v err=%v", adminPage, err)
	}
	if sellerLedgerID == "" {
		t.Fatal("seller ledger was not created")
	}
}
