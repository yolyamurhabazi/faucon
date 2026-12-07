package commerce

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (repository *PostgresRepository) GetPayoutSummary(ctx context.Context, sellerID, currency string) (PayoutSummary, error) {
	var ledgerID string
	err := repository.pool.QueryRow(ctx, `SELECT id::text FROM commerce.ledger_accounts WHERE owner_account_id=$1::uuid AND purpose='seller_payable' AND currency=$2 AND status='active' ORDER BY created_at,id LIMIT 1`, sellerID, currency).Scan(&ledgerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return PayoutSummary{Currency: currency}, nil
	}
	if err != nil {
		return PayoutSummary{}, err
	}
	return payoutSummary(ctx, repository.pool, ledgerID, sellerID, currency)
}

func (repository *PostgresRepository) CreatePayout(ctx context.Context, sellerID, requestID string, input PayoutRequestInput) (Payout, error) {
	return offlineMutation(ctx, repository.pool, "commerce.payout.create", sellerID, requestID, input, func(tx pgx.Tx) (Payout, error) {
		var ledgerID, ownerID, purpose, currency string
		if err := tx.QueryRow(ctx, `SELECT id::text,COALESCE(owner_account_id::text,''),purpose,currency FROM commerce.ledger_accounts WHERE owner_account_id=$1::uuid AND purpose='seller_payable' AND currency=$2 AND status='active' ORDER BY created_at,id LIMIT 1 FOR UPDATE`, sellerID, input.Currency).Scan(&ledgerID, &ownerID, &purpose, &currency); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return Payout{}, ErrPayoutBalance
			}
			return Payout{}, err
		}
		if ownerID != sellerID || purpose != "seller_payable" || currency != input.Currency {
			return Payout{}, ErrPayoutState
		}
		summary, err := payoutSummary(ctx, tx, ledgerID, sellerID, currency)
		if err != nil {
			return Payout{}, err
		}
		if input.AmountMinor > summary.AvailableMinor {
			return Payout{}, ErrPayoutBalance
		}
		payoutID := uuid.NewString()
		if _, err = tx.Exec(ctx, `INSERT INTO commerce.payout_requests(id,seller_account_id,ledger_account_id,currency,amount_minor,destination_label,request_idempotency_key) VALUES($1::uuid,$2::uuid,$3::uuid,$4,$5,$6,$7::uuid)`, payoutID, sellerID, ledgerID, currency, input.AmountMinor, input.DestinationLabel, requestID); err != nil {
			return Payout{}, err
		}
		if err = recordOfflineMutation(ctx, tx, sellerID, "seller_payout", payoutID, "commerce.payout.requested", "CommerceSellerPayoutRequested", map[string]any{"currency": currency, "amount_minor": input.AmountMinor}); err != nil {
			return Payout{}, err
		}
		return loadPayout(ctx, tx, payoutID)
	})
}

func (repository *PostgresRepository) ListPayouts(ctx context.Context, query PayoutQuery) (PayoutPage, error) {
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 || query.PerPage > 50 {
		query.PerPage = 20
	}
	filter := ` WHERE ($1='' OR payout.seller_account_id=$1::uuid) AND ($2='' OR payout.status=$2) AND ($3='' OR payout.currency=$3) AND ($4='' OR seller.display_name ILIKE '%'||$4||'%' OR seller.email ILIKE '%'||$4||'%' OR payout.id::text=$4 OR payout.destination_label ILIKE '%'||$4||'%')`
	var total int
	if err := repository.pool.QueryRow(ctx, `SELECT count(*)::int FROM commerce.payout_requests payout JOIN identity.accounts seller ON seller.id=payout.seller_account_id`+filter, query.SellerID, query.Status, query.Currency, query.Search).Scan(&total); err != nil {
		return PayoutPage{}, err
	}
	pages := int(math.Ceil(float64(total) / float64(query.PerPage)))
	if pages < 1 {
		pages = 1
	}
	if query.Page > pages {
		query.Page = pages
	}
	rows, err := repository.pool.Query(ctx, payoutSelect+filter+` ORDER BY payout.requested_at DESC,payout.id DESC LIMIT $5 OFFSET $6`, query.SellerID, query.Status, query.Currency, query.Search, query.PerPage, (query.Page-1)*query.PerPage)
	if err != nil {
		return PayoutPage{}, err
	}
	defer rows.Close()
	items := []Payout{}
	for rows.Next() {
		item, scanErr := scanPayout(rows)
		if scanErr != nil {
			return PayoutPage{}, scanErr
		}
		items = append(items, item)
	}
	return PayoutPage{Items: items, Page: query.Page, Pages: pages, Total: total}, rows.Err()
}

func (repository *PostgresRepository) ReviewPayout(ctx context.Context, actorID, payoutID, requestID string, decision PayoutDecision) (Payout, error) {
	decision.Action = strings.ToLower(strings.TrimSpace(decision.Action))
	decision.Provider = strings.ToLower(strings.TrimSpace(decision.Provider))
	decision.ProviderReference = strings.TrimSpace(decision.ProviderReference)
	decision.Reason = strings.TrimSpace(decision.Reason)
	if decision.Action != "complete" && decision.Action != "reject" {
		return Payout{}, ErrPayoutState
	}
	if decision.Action == "complete" && (!paymentProviderPattern.MatchString(decision.Provider) || !payoutReferencePattern.MatchString(decision.ProviderReference)) {
		return Payout{}, ErrPayoutReference
	}
	return offlineMutation(ctx, repository.pool, "commerce.payout."+decision.Action, actorID, requestID, decision, func(tx pgx.Tx) (Payout, error) {
		var sellerID, ledgerID, status, currency string
		var amount int64
		var requestedAt time.Time
		if err := tx.QueryRow(ctx, `SELECT seller_account_id::text,ledger_account_id::text,status,currency,amount_minor,requested_at FROM commerce.payout_requests WHERE id=$1::uuid FOR UPDATE`, payoutID).Scan(&sellerID, &ledgerID, &status, &currency, &amount, &requestedAt); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return Payout{}, ErrNotFound
			}
			return Payout{}, err
		}
		if status != "requested" {
			return Payout{}, ErrPayoutState
		}
		var ownerID, purpose, accountCurrency string
		if err := tx.QueryRow(ctx, `SELECT COALESCE(owner_account_id::text,''),purpose,currency FROM commerce.ledger_accounts WHERE id=$1::uuid FOR UPDATE`, ledgerID).Scan(&ownerID, &purpose, &accountCurrency); err != nil {
			return Payout{}, err
		}
		if ownerID != sellerID || purpose != "seller_payable" || accountCurrency != currency {
			return Payout{}, ErrPayoutState
		}
		if decision.Action == "reject" {
			if _, err := tx.Exec(ctx, `UPDATE commerce.payout_requests SET status='rejected',reviewed_by=$2::uuid,reviewed_at=CURRENT_TIMESTAMP,rejected_at=CURRENT_TIMESTAMP,rejection_reason=$3,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND status='requested'`, payoutID, actorID, decision.Reason); err != nil {
				return Payout{}, err
			}
			if err := recordOfflineMutation(ctx, tx, actorID, "seller_payout", payoutID, "commerce.payout.rejected", "CommerceSellerPayoutRejected", map[string]any{"currency": currency, "amount_minor": amount, "seller_public_id": sellerID}); err != nil {
				return Payout{}, err
			}
			return loadPayout(ctx, tx, payoutID)
		}

		var ledgerBalance int64
		if err := tx.QueryRow(ctx, `SELECT COALESCE(sum(CASE entry.side WHEN 'credit' THEN entry.amount_minor ELSE -entry.amount_minor END),0)::bigint FROM commerce.ledger_entries entry JOIN commerce.ledger_transactions transaction_value ON transaction_value.id=entry.transaction_id AND transaction_value.status='posted' WHERE entry.ledger_account_id=$1::uuid`, ledgerID).Scan(&ledgerBalance); err != nil {
			return Payout{}, err
		}
		if ledgerBalance < amount {
			return Payout{}, ErrPayoutBalance
		}
		completedAt, err := time.Parse(time.RFC3339, decision.CompletedAt)
		if err != nil {
			return Payout{}, err
		}
		if completedAt.Before(requestedAt.Add(-5*time.Minute)) || completedAt.After(time.Now().Add(5*time.Minute)) {
			return Payout{}, ErrPayoutState
		}
		referenceDigest := sha256.Sum256([]byte(decision.Provider + "\x00" + decision.ProviderReference))
		referenceHash := hex.EncodeToString(referenceDigest[:])
		referenceLast4 := decision.ProviderReference[len(decision.ProviderReference)-4:]
		transactionID := uuid.NewString()
		metadata, err := json.Marshal(map[string]string{"payout_public_id": payoutID, "provider": decision.Provider, "seller_public_id": sellerID})
		if err != nil {
			return Payout{}, err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO commerce.ledger_transactions(id,source_type,source_id,event_type,currency,status,created_by,idempotency_key,safe_metadata,effective_at) VALUES($1::uuid,'seller_payout',$2::uuid,'payout_completed',$3,'draft',$4::uuid,$5::uuid,$6::jsonb,$7::timestamptz)`, transactionID, payoutID, currency, actorID, requestID, metadata, completedAt); err != nil {
			return Payout{}, err
		}
		clearingID, err := ensureLedgerAccount(ctx, tx, "asset:payout:"+decision.Provider+":clearing:"+currency, nil, "asset", "provider_clearing", currency)
		if err != nil {
			return Payout{}, err
		}
		if err = insertLedgerEntry(ctx, tx, transactionID, ledgerID, 1, "debit", amount, "Seller payout"); err != nil {
			return Payout{}, err
		}
		if err = insertLedgerEntry(ctx, tx, transactionID, clearingID, 2, "credit", amount, "External payout transfer"); err != nil {
			return Payout{}, err
		}
		if _, err = tx.Exec(ctx, `UPDATE commerce.ledger_transactions SET status='posted',posted_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND status='draft'`, transactionID); err != nil {
			return Payout{}, err
		}
		result, err := tx.Exec(ctx, `UPDATE commerce.payout_requests SET status='completed',completion_transaction_id=$2::uuid,provider=$3,provider_reference_hash=$4,provider_reference_last4=$5,reviewed_by=$6::uuid,reviewed_at=CURRENT_TIMESTAMP,completed_at=$7::timestamptz,updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid AND status='requested'`, payoutID, transactionID, decision.Provider, referenceHash, referenceLast4, actorID, completedAt)
		if isConstraint(err, "commerce_payout_provider_reference_unique") {
			return Payout{}, ErrPayoutReference
		}
		if err != nil {
			return Payout{}, err
		}
		if result.RowsAffected() != 1 {
			return Payout{}, ErrPayoutState
		}
		if _, err = tx.Exec(ctx, `INSERT INTO platform.outbox_events(aggregate_type,aggregate_id,event_type,payload,metadata) VALUES('commerce_ledger_transaction',$1,'CommerceSellerPayoutPosted',jsonb_build_object('transaction_public_id',$1::text,'payout_public_id',$2::text,'seller_public_id',$3::text,'currency',$4::text,'amount_minor',$5::bigint),'{"contains_private_data":false}'::jsonb)`, transactionID, payoutID, sellerID, currency, amount); err != nil {
			return Payout{}, err
		}
		if err = recordOfflineMutation(ctx, tx, actorID, "seller_payout", payoutID, "commerce.payout.completed", "CommerceSellerPayoutCompleted", map[string]any{"currency": currency, "amount_minor": amount, "provider": decision.Provider, "seller_public_id": sellerID, "transaction_public_id": transactionID}); err != nil {
			return Payout{}, err
		}
		return loadPayout(ctx, tx, payoutID)
	})
}

type payoutSummaryQueryer interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func payoutSummary(ctx context.Context, queryer payoutSummaryQueryer, ledgerID, sellerID, currency string) (PayoutSummary, error) {
	var balance, pending, completed int64
	err := queryer.QueryRow(ctx, `SELECT
COALESCE((SELECT sum(CASE entry.side WHEN 'credit' THEN entry.amount_minor ELSE -entry.amount_minor END) FROM commerce.ledger_entries entry JOIN commerce.ledger_transactions transaction_value ON transaction_value.id=entry.transaction_id AND transaction_value.status='posted' WHERE entry.ledger_account_id=$1::uuid),0)::bigint,
COALESCE((SELECT sum(amount_minor) FROM commerce.payout_requests WHERE seller_account_id=$2::uuid AND ledger_account_id=$1::uuid AND currency=$3 AND status='requested'),0)::bigint,
COALESCE((SELECT sum(amount_minor) FROM commerce.payout_requests WHERE seller_account_id=$2::uuid AND ledger_account_id=$1::uuid AND currency=$3 AND status='completed'),0)::bigint`, ledgerID, sellerID, currency).Scan(&balance, &pending, &completed)
	if err != nil {
		return PayoutSummary{}, err
	}
	available := balance - pending
	if available < 0 {
		available = 0
	}
	return PayoutSummary{Currency: currency, LedgerBalanceMinor: balance, PendingMinor: pending, AvailableMinor: available, CompletedMinor: completed}, nil
}

const payoutSelect = `SELECT payout.id::text,payout.seller_account_id::text,seller.display_name,payout.status,payout.currency,payout.amount_minor,payout.destination_label,COALESCE(payout.provider,''),COALESCE(payout.provider_reference_last4,''),COALESCE(payout.rejection_reason,''),payout.requested_at,payout.reviewed_at,payout.completed_at,payout.rejected_at,COALESCE(payout.completion_transaction_id::text,'') FROM commerce.payout_requests payout JOIN identity.accounts seller ON seller.id=payout.seller_account_id`

func loadPayout(ctx context.Context, queryer payoutSummaryQueryer, payoutID string) (Payout, error) {
	item, err := scanPayout(queryer.QueryRow(ctx, payoutSelect+` WHERE payout.id=$1::uuid`, payoutID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Payout{}, ErrNotFound
	}
	return item, err
}

type payoutScanner interface{ Scan(...any) error }

func scanPayout(row payoutScanner) (Payout, error) {
	var item Payout
	var requested time.Time
	var reviewed, completed, rejected *time.Time
	err := row.Scan(&item.PublicID, &item.SellerID, &item.SellerName, &item.Status, &item.Currency, &item.AmountMinor, &item.DestinationLabel, &item.Provider, &item.ProviderReferenceLast4, &item.RejectionReason, &requested, &reviewed, &completed, &rejected, &item.TransactionID)
	if err != nil {
		return Payout{}, err
	}
	item.RequestedAt = requested.UTC().Format(time.RFC3339Nano)
	if reviewed != nil {
		item.ReviewedAt = reviewed.UTC().Format(time.RFC3339Nano)
	}
	if completed != nil {
		item.CompletedAt = completed.UTC().Format(time.RFC3339Nano)
	}
	if rejected != nil {
		item.RejectedAt = rejected.UTC().Format(time.RFC3339Nano)
	}
	return item, nil
}
