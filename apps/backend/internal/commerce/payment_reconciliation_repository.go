package commerce

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type internalPaymentRecord struct {
	AttemptID, OrderID, ProviderReference, Status, Currency string
	AmountMinor                                             int64
}

func (repository *PostgresRepository) CreatePaymentReconciliation(ctx context.Context, actorID, requestID string, input PaymentReconciliationInput) (PaymentReconciliation, error) {
	return offlineMutation(ctx, repository.pool, "commerce.payment.reconciliation.create", actorID, requestID, input, func(tx pgx.Tx) (PaymentReconciliation, error) {
		start, err := time.Parse(time.RFC3339, input.PeriodStart)
		if err != nil {
			return PaymentReconciliation{}, err
		}
		end, err := time.Parse(time.RFC3339, input.PeriodEnd)
		if err != nil {
			return PaymentReconciliation{}, err
		}
		statementReferences := make([]string, 0, len(input.Records))
		for _, record := range input.Records {
			statementReferences = append(statementReferences, record.ProviderReference)
		}
		rows, err := tx.Query(ctx, `SELECT id::text,order_id::text,provider_reference,status,currency,amount_minor FROM commerce.payment_attempts WHERE provider=$1 AND (currency=$2 OR provider_reference=ANY($5::varchar[])) AND updated_at >= $3 AND updated_at < $4 AND status IN ('captured','refunded','failed','cancelled') ORDER BY provider_reference,id FOR SHARE`, input.Provider, input.Currency, start, end, statementReferences)
		if err != nil {
			return PaymentReconciliation{}, err
		}
		internal := map[string]internalPaymentRecord{}
		for rows.Next() {
			var record internalPaymentRecord
			if err = rows.Scan(&record.AttemptID, &record.OrderID, &record.ProviderReference, &record.Status, &record.Currency, &record.AmountMinor); err != nil {
				rows.Close()
				return PaymentReconciliation{}, err
			}
			internal[record.ProviderReference] = record
		}
		if err = rows.Err(); err != nil {
			rows.Close()
			return PaymentReconciliation{}, err
		}
		rows.Close()

		lines := make([]PaymentReconciliationLine, 0, len(input.Records)+len(internal))
		seen := make(map[string]struct{}, len(input.Records))
		var statementTotal, internalTotal int64
		matched := 0
		for _, statement := range input.Records {
			statementAmount := statement.AmountMinor
			statementTotal += statement.AmountMinor
			line := PaymentReconciliationLine{PublicID: uuid.NewString(), ProviderReference: statement.ProviderReference, Source: "statement", Result: "missing_internal", StatementStatus: statement.Status, StatementAmountMinor: &statementAmount, Currency: statement.Currency}
			seen[statement.ProviderReference] = struct{}{}
			if value, ok := internal[statement.ProviderReference]; ok {
				internalAmount := value.AmountMinor
				line.PaymentAttemptID, line.OrderID, line.InternalStatus, line.InternalAmountMinor = value.AttemptID, value.OrderID, value.Status, &internalAmount
				switch {
				case statement.Currency != value.Currency:
					line.Result = "currency_mismatch"
				case statement.AmountMinor != value.AmountMinor:
					line.Result = "amount_mismatch"
				case statement.Status != value.Status:
					line.Result = "status_mismatch"
				default:
					line.Result = "matched"
					matched++
				}
			}
			lines = append(lines, line)
		}
		for reference, value := range internal {
			if value.Currency == input.Currency {
				internalTotal += value.AmountMinor
			}
			if _, ok := seen[reference]; ok {
				continue
			}
			amount := value.AmountMinor
			lines = append(lines, PaymentReconciliationLine{PublicID: uuid.NewString(), ProviderReference: reference, Source: "internal", Result: "missing_provider", InternalStatus: value.Status, InternalAmountMinor: &amount, Currency: value.Currency, PaymentAttemptID: value.AttemptID, OrderID: value.OrderID})
		}
		discrepancies := len(lines) - matched
		status := "balanced"
		if discrepancies > 0 || statementTotal != internalTotal {
			status = "review_required"
		}
		runID := uuid.NewString()
		statementHash := reconciliationStatementHash(input)
		_, err = tx.Exec(ctx, `INSERT INTO commerce.payment_reconciliation_runs(id,provider,statement_reference,period_start,period_end,currency,status,statement_count,internal_count,matched_count,discrepancy_count,statement_total_minor,internal_total_minor,statement_hash,created_by,idempotency_key) VALUES($1::uuid,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15::uuid,$16::uuid)`, runID, input.Provider, input.StatementReference, start, end, input.Currency, status, len(input.Records), len(internal), matched, discrepancies, statementTotal, internalTotal, statementHash, actorID, requestID)
		if isConstraint(err, "commerce_payment_reconciliation_provider_reference_unique") {
			return PaymentReconciliation{}, ErrReconciliationReference
		}
		if err != nil {
			return PaymentReconciliation{}, err
		}
		for _, line := range lines {
			if _, err = tx.Exec(ctx, `INSERT INTO commerce.payment_reconciliation_lines(id,run_id,provider_reference,source,result,statement_status,internal_status,statement_amount_minor,internal_amount_minor,currency,payment_attempt_id,order_id) VALUES($1::uuid,$2::uuid,$3,$4,$5,NULLIF($6,''),NULLIF($7,''),$8,$9,$10,NULLIF($11,'')::uuid,NULLIF($12,'')::uuid)`, line.PublicID, runID, line.ProviderReference, line.Source, line.Result, line.StatementStatus, line.InternalStatus, line.StatementAmountMinor, line.InternalAmountMinor, line.Currency, line.PaymentAttemptID, line.OrderID); err != nil {
				return PaymentReconciliation{}, err
			}
		}
		if err = recordOfflineMutation(ctx, tx, actorID, "payment_reconciliation", runID, "commerce.payment_reconciliation_created", "CommercePaymentReconciliationCreated", map[string]any{"provider": input.Provider, "currency": input.Currency, "status": status, "statement_count": len(input.Records), "internal_count": len(internal), "matched_count": matched, "discrepancy_count": discrepancies}); err != nil {
			return PaymentReconciliation{}, err
		}
		return PaymentReconciliation{PublicID: runID, Provider: input.Provider, StatementReference: input.StatementReference, PeriodStart: start.UTC().Format(time.RFC3339Nano), PeriodEnd: end.UTC().Format(time.RFC3339Nano), Currency: input.Currency, Status: status, StatementCount: len(input.Records), InternalCount: len(internal), MatchedCount: matched, DiscrepancyCount: discrepancies, StatementTotalMinor: statementTotal, InternalTotalMinor: internalTotal, CreatedAt: time.Now().UTC().Format(time.RFC3339Nano), Lines: lines}, nil
	})
}

func (repository *PostgresRepository) ListPaymentReconciliations(ctx context.Context, query PaymentReconciliationQuery) (PaymentReconciliationPage, error) {
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 || query.PerPage > 50 {
		query.PerPage = 20
	}
	var total int
	if err := repository.pool.QueryRow(ctx, `SELECT count(*)::int FROM commerce.payment_reconciliation_runs WHERE ($1='' OR provider=$1) AND ($2='' OR status=$2)`, query.Provider, query.Status).Scan(&total); err != nil {
		return PaymentReconciliationPage{}, err
	}
	pages := int(math.Ceil(float64(total) / float64(query.PerPage)))
	if pages < 1 {
		pages = 1
	}
	if query.Page > pages {
		query.Page = pages
	}
	rows, err := repository.pool.Query(ctx, `SELECT id::text,provider,statement_reference,period_start,period_end,currency,status,statement_count,internal_count,matched_count,discrepancy_count,statement_total_minor,internal_total_minor,created_at FROM commerce.payment_reconciliation_runs WHERE ($1='' OR provider=$1) AND ($2='' OR status=$2) ORDER BY created_at DESC,id DESC LIMIT $3 OFFSET $4`, query.Provider, query.Status, query.PerPage, (query.Page-1)*query.PerPage)
	if err != nil {
		return PaymentReconciliationPage{}, err
	}
	defer rows.Close()
	items := []PaymentReconciliation{}
	for rows.Next() {
		value, scanErr := scanPaymentReconciliation(rows)
		if scanErr != nil {
			return PaymentReconciliationPage{}, scanErr
		}
		items = append(items, value)
	}
	return PaymentReconciliationPage{Items: items, Page: query.Page, Pages: pages, Total: total}, rows.Err()
}

func (repository *PostgresRepository) GetPaymentReconciliation(ctx context.Context, identifier string) (PaymentReconciliation, error) {
	row := repository.pool.QueryRow(ctx, `SELECT id::text,provider,statement_reference,period_start,period_end,currency,status,statement_count,internal_count,matched_count,discrepancy_count,statement_total_minor,internal_total_minor,created_at FROM commerce.payment_reconciliation_runs WHERE id=$1::uuid`, identifier)
	result, err := scanPaymentReconciliation(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return PaymentReconciliation{}, ErrNotFound
	}
	if err != nil {
		return PaymentReconciliation{}, err
	}
	rows, err := repository.pool.Query(ctx, `SELECT id::text,provider_reference,source,result,COALESCE(statement_status,''),COALESCE(internal_status,''),statement_amount_minor,internal_amount_minor,currency,COALESCE(payment_attempt_id::text,''),COALESCE(order_id::text,'') FROM commerce.payment_reconciliation_lines WHERE run_id=$1::uuid ORDER BY CASE result WHEN 'matched' THEN 1 ELSE 0 END,provider_reference`, identifier)
	if err != nil {
		return PaymentReconciliation{}, err
	}
	defer rows.Close()
	result.Lines = []PaymentReconciliationLine{}
	for rows.Next() {
		var line PaymentReconciliationLine
		if err = rows.Scan(&line.PublicID, &line.ProviderReference, &line.Source, &line.Result, &line.StatementStatus, &line.InternalStatus, &line.StatementAmountMinor, &line.InternalAmountMinor, &line.Currency, &line.PaymentAttemptID, &line.OrderID); err != nil {
			return PaymentReconciliation{}, err
		}
		result.Lines = append(result.Lines, line)
	}
	return result, rows.Err()
}

type paymentReconciliationScanner interface{ Scan(...any) error }

func scanPaymentReconciliation(row paymentReconciliationScanner) (PaymentReconciliation, error) {
	var value PaymentReconciliation
	var start, end, created time.Time
	err := row.Scan(&value.PublicID, &value.Provider, &value.StatementReference, &start, &end, &value.Currency, &value.Status, &value.StatementCount, &value.InternalCount, &value.MatchedCount, &value.DiscrepancyCount, &value.StatementTotalMinor, &value.InternalTotalMinor, &created)
	value.PeriodStart = start.UTC().Format(time.RFC3339Nano)
	value.PeriodEnd = end.UTC().Format(time.RFC3339Nano)
	value.CreatedAt = created.UTC().Format(time.RFC3339Nano)
	return value, err
}

func reconciliationStatementHash(input PaymentReconciliationInput) string {
	encoded, _ := json.Marshal(input)
	return hashHex(encoded)
}
