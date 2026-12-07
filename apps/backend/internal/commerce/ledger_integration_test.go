package commerce

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestLedgerRejectsUnbalancedPostingAndFreezesPostedRows(t *testing.T) {
	databaseURL := os.Getenv("LMS_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("LMS_TEST_POSTGRES_URL is not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	transactionID, sourceID := uuid.NewString(), uuid.NewString()
	debitID, creditID := uuid.NewString(), uuid.NewString()
	cleanup := func() {
		tx, beginErr := pool.Begin(context.Background())
		if beginErr != nil {
			return
		}
		_, _ = tx.Exec(context.Background(), `SET LOCAL lms.allow_ledger_maintenance='true'`)
		_, _ = tx.Exec(context.Background(), `DELETE FROM commerce.ledger_entries WHERE transaction_id=$1::uuid`, transactionID)
		_, _ = tx.Exec(context.Background(), `DELETE FROM commerce.ledger_transactions WHERE id=$1::uuid`, transactionID)
		_, _ = tx.Exec(context.Background(), `DELETE FROM commerce.ledger_accounts WHERE id=ANY($1::uuid[])`, []string{debitID, creditID})
		_ = tx.Commit(context.Background())
	}
	defer cleanup()

	if _, err := pool.Exec(ctx, `INSERT INTO commerce.ledger_accounts(id,account_key,account_type,purpose,currency) VALUES($1::uuid,$3,'asset','offline_clearing','USD'),($2::uuid,$4,'liability','tax_payable','USD')`, debitID, creditID, "qa:debit:"+transactionID, "qa:credit:"+transactionID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO commerce.ledger_transactions(id,source_type,source_id,event_type,currency,status) VALUES($1::uuid,'qa_probe',$2::uuid,'balance_check','USD','draft')`, transactionID, sourceID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO commerce.ledger_entries(transaction_id,ledger_account_id,sequence,side,amount_minor) VALUES($1::uuid,$2::uuid,1,'debit',100)`, transactionID, debitID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE commerce.ledger_transactions SET status='posted',posted_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, transactionID); err == nil {
		t.Fatal("unbalanced transaction unexpectedly posted")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO commerce.ledger_entries(transaction_id,ledger_account_id,sequence,side,amount_minor) VALUES($1::uuid,$2::uuid,2,'credit',100)`, transactionID, creditID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE commerce.ledger_transactions SET status='posted',posted_at=CURRENT_TIMESTAMP WHERE id=$1::uuid`, transactionID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM commerce.ledger_entries WHERE transaction_id=$1::uuid`, transactionID); err == nil {
		t.Fatal("posted ledger entries unexpectedly deleted without maintenance guard")
	}
}
