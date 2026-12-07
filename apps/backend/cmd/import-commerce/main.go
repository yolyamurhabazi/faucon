package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"lms.local/platform/internal/platform/config"
)

func main() {
	runID := flag.String("run", "", "loaded/reconciled migration run UUID")
	flag.Parse()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg := config.Load()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, cfg.PostgresURL)
	if err != nil {
		logger.Error("open PostgreSQL pool", "error", err)
		os.Exit(1)
	}
	defer pool.Close()
	selectedRun, generatedAt, err := resolveRun(ctx, pool, strings.TrimSpace(*runID))
	if err != nil {
		logger.Error("resolve migration run", "error", err)
		os.Exit(1)
	}
	if err := importCommerce(ctx, pool, selectedRun, generatedAt); err != nil {
		logger.Error("import commerce", "run_id", selectedRun, "error", err)
		os.Exit(1)
	}
	logger.Info("commerce imported", "run_id", selectedRun, "generated_at", generatedAt)
}

func resolveRun(ctx context.Context, pool *pgxpool.Pool, requested string) (string, time.Time, error) {
	query := `SELECT run.id::text,run.generated_at FROM migration.runs run WHERE run.status IN ('loaded','reconciled') AND EXISTS(SELECT 1 FROM migration.active_source_rows row WHERE row.run_id=run.id)`
	arguments := []any{}
	if requested != "" {
		query += ` AND run.id=$1::uuid`
		arguments = append(arguments, requested)
	}
	query += ` ORDER BY run.started_at DESC LIMIT 1`
	var id string
	var generatedAt time.Time
	if err := pool.QueryRow(ctx, query, arguments...).Scan(&id, &generatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", time.Time{}, errors.New("no loaded or reconciled migration run is available")
		}
		return "", time.Time{}, err
	}
	return id, generatedAt, nil
}

func importCommerce(ctx context.Context, pool *pgxpool.Pool, runID string, generatedAt time.Time) error {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('commerce-import'))`); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `SET LOCAL TIME ZONE 'UTC'`); err != nil {
		return err
	}
	var currency string
	if err := tx.QueryRow(ctx, `SELECT upper(((payload->>'value')::jsonb->>'currency')) FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='setting_translations' AND payload->>'setting_id'='2' ORDER BY (payload->>'locale'='en') DESC LIMIT 1`, runID).Scan(&currency); err != nil {
		return fmt.Errorf("resolve legacy base currency: %w", err)
	}
	factor, ok := sourceCurrencyFactor(currency)
	if !ok {
		return fmt.Errorf("legacy currency %s has no reviewed minor-unit mapping", currency)
	}
	if err := importProductCatalog(ctx, tx, runID, generatedAt, currency, factor); err != nil {
		return err
	}
	if err := importDiscountCodes(ctx, tx, runID, generatedAt, currency, factor); err != nil {
		return err
	}
	var nonZero int
	if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='sales' AND (COALESCE(NULLIF(payload->>'amount','')::numeric,0)<>0 OR COALESCE(NULLIF(payload->>'tax','')::numeric,0)<>0 OR COALESCE(NULLIF(payload->>'commission','')::numeric,0)<>0 OR COALESCE(NULLIF(payload->>'discount','')::numeric,0)<>0 OR COALESCE(NULLIF(payload->>'total_amount','')::numeric,0)<>0)`, runID).Scan(&nonZero); err != nil {
		return err
	}
	if nonZero != 0 {
		return fmt.Errorf("%d non-zero legacy sales require an opening-balance review before import", nonZero)
	}
	if _, err := tx.Exec(ctx, `
WITH source AS (
    SELECT payload FROM migration.active_source_rows
    WHERE run_id=$1::uuid AND table_name='sales' AND payload->>'type'='webinar' AND NULLIF(payload->>'webinar_id','') IS NOT NULL
), normalized AS (
    SELECT payload,
           round(COALESCE(NULLIF(payload->>'amount','')::numeric,0)*$3)::bigint AS amount_minor,
           round(COALESCE(NULLIF(payload->>'discount','')::numeric,0)*$3)::bigint AS discount_minor,
           round(COALESCE(NULLIF(payload->>'tax','')::numeric,0)*$3)::bigint AS tax_minor,
           round(COALESCE(NULLIF(payload->>'commission','')::numeric,0)*$3)::bigint AS commission_minor,
           round(COALESCE(NULLIF(payload->>'total_amount','')::numeric,0)*$3)::bigint AS total_minor
    FROM source
)
INSERT INTO commerce.sales(id,legacy_id,buyer_account_id,seller_account_id,course_id,item_kind,payment_method,status,currency,amount_minor,discount_minor,tax_minor,commission_minor,total_minor,seller_net_minor,access_granted,sold_at,refunded_at,created_at)
SELECT md5('commerce-sale:'||(payload->>'id'))::uuid,(payload->>'id')::bigint,buyer.id,seller.id,course.id,'course',
       COALESCE(NULLIF(payload->>'payment_method',''),'legacy'),
       CASE WHEN NULLIF(payload->>'refund_at','') IS NULL THEN 'active' ELSE 'refunded' END,
       $4,amount_minor,discount_minor,tax_minor,commission_minor,total_minor,total_minor-tax_minor-commission_minor,
       COALESCE(NULLIF(payload->>'access_to_purchased_item','')::integer,1)<>0,
       COALESCE(to_timestamp(NULLIF(payload->>'created_at','')::double precision),$2::timestamptz),
       CASE WHEN NULLIF(payload->>'refund_at','') IS NULL THEN NULL ELSE to_timestamp((payload->>'refund_at')::double precision) END,
       COALESCE(to_timestamp(NULLIF(payload->>'created_at','')::double precision),$2::timestamptz)
FROM normalized
JOIN identity.accounts buyer ON buyer.legacy_id=(payload->>'buyer_id')::bigint
JOIN identity.accounts seller ON seller.legacy_id=(payload->>'seller_id')::bigint
JOIN learning.courses course ON course.legacy_id=(payload->>'webinar_id')::bigint
ON CONFLICT(legacy_id) DO UPDATE SET
    buyer_account_id=EXCLUDED.buyer_account_id,seller_account_id=EXCLUDED.seller_account_id,course_id=EXCLUDED.course_id,
    payment_method=EXCLUDED.payment_method,status=EXCLUDED.status,currency=EXCLUDED.currency,amount_minor=EXCLUDED.amount_minor,
    discount_minor=EXCLUDED.discount_minor,tax_minor=EXCLUDED.tax_minor,commission_minor=EXCLUDED.commission_minor,
    total_minor=EXCLUDED.total_minor,seller_net_minor=EXCLUDED.seller_net_minor,access_granted=EXCLUDED.access_granted,
    sold_at=EXCLUDED.sold_at,refunded_at=EXCLUDED.refunded_at`, runID, generatedAt, factor, currency); err != nil {
		return fmt.Errorf("import legacy sales: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO migration.id_map(run_id,domain,source_table,source_key,target_schema,target_table,target_id)
SELECT $1::uuid,'commerce','sales',legacy_id::text,'commerce','sales',id FROM commerce.sales WHERE legacy_id IS NOT NULL
ON CONFLICT(run_id,source_table,source_key) DO UPDATE SET target_schema=EXCLUDED.target_schema,target_table=EXCLUDED.target_table,target_id=EXCLUDED.target_id`, runID); err != nil {
		return err
	}
	var expected, actual int
	if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='sales' AND payload->>'type'='webinar' AND NULLIF(payload->>'webinar_id','') IS NOT NULL`, runID).Scan(&expected); err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM commerce.sales WHERE legacy_id IS NOT NULL`).Scan(&actual); err != nil {
		return err
	}
	passed := expected == actual
	if _, err := tx.Exec(ctx, `DELETE FROM migration.reconciliation_results WHERE run_id=$1::uuid AND domain='commerce' AND check_name='legacy_sales_count'`, runID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO migration.reconciliation_results(run_id,domain,check_name,source_table,target_table,expected_value,actual_value,passed,details) VALUES($1::uuid,'commerce','legacy_sales_count','sales','commerce.sales',jsonb_build_object('rows',$2::int),jsonb_build_object('rows',$3::int),$4,jsonb_build_object('currency',$5::text,'minor_factor',$6::bigint,'non_zero_sales',0))`, runID, expected, actual, passed, currency, factor); err != nil {
		return err
	}
	if !passed {
		return fmt.Errorf("commerce reconciliation failed for sales: source=%d target=%d", expected, actual)
	}
	return tx.Commit(ctx)
}

func importDiscountCodes(ctx context.Context, tx pgx.Tx, runID string, generatedAt time.Time, currency string, factor int64) error {
	var invalid int
	if err := tx.QueryRow(ctx, `
SELECT count(*)::int
FROM migration.active_source_rows
WHERE run_id=$1::uuid AND table_name='discounts' AND (
    COALESCE(payload->>'source','') NOT IN ('all','course')
    OR COALESCE(payload->>'discount_type','') NOT IN ('percentage','fixed_amount')
    OR COALESCE(payload->>'user_type','') NOT IN ('all_users','special_users')
    OR COALESCE(payload->>'status','') NOT IN ('active','inactive')
    OR COALESCE(payload->>'code','') !~ '^[A-Za-z0-9][A-Za-z0-9_-]{2,63}$'
    OR btrim(COALESCE(payload->>'title',''))=''
    OR length(payload->>'title')>160
    OR COALESCE(NULLIF(payload->>'count','')::integer,0)<1
    OR NULLIF(payload->>'expired_at','') IS NULL
    OR COALESCE(NULLIF(payload->>'expired_at','')::double precision,0)<=COALESCE(NULLIF(payload->>'created_at','')::double precision,0)
    OR (payload->>'discount_type'='percentage' AND COALESCE(NULLIF(payload->>'percent','')::integer,0) NOT BETWEEN 1 AND 100)
    OR (payload->>'discount_type'='fixed_amount' AND COALESCE(NULLIF(payload->>'amount','')::numeric,0)<=0)
    OR COALESCE(NULLIF(payload->>'max_amount','')::numeric,0)<0
    OR COALESCE(NULLIF(payload->>'minimum_order','')::numeric,0)<0
)`, runID).Scan(&invalid); err != nil {
		return fmt.Errorf("validate legacy discount codes: %w", err)
	}
	if invalid != 0 {
		return fmt.Errorf("%d legacy discount codes require review because their type, source, value, dates, code or title cannot be preserved safely", invalid)
	}

	var duplicateCodes int
	if err := tx.QueryRow(ctx, `
SELECT count(*)::int FROM (
    SELECT lower(payload->>'code')
    FROM migration.active_source_rows
    WHERE run_id=$1::uuid AND table_name='discounts'
    GROUP BY lower(payload->>'code') HAVING count(*)>1
) duplicates`, runID).Scan(&duplicateCodes); err != nil {
		return fmt.Errorf("validate legacy discount code uniqueness: %w", err)
	}
	if duplicateCodes != 0 {
		return fmt.Errorf("%d case-insensitive legacy discount code collisions require manual review", duplicateCodes)
	}

	if _, err := tx.Exec(ctx, `
INSERT INTO commerce.discount_codes(
    id,legacy_id,creator_account_id,title,code,status,discount_type,source,user_scope,currency,
    percent,amount_minor,max_amount_minor,minimum_order_minor,usage_limit,
    first_purchase_only,private,starts_at,expires_at,created_at,updated_at
)
SELECT md5('commerce-discount:'||(row.payload->>'id'))::uuid,
       (row.payload->>'id')::bigint,creator.id,btrim(row.payload->>'title'),btrim(row.payload->>'code'),
       row.payload->>'status',row.payload->>'discount_type',row.payload->>'source',row.payload->>'user_type',$4,
       CASE WHEN row.payload->>'discount_type'='percentage' THEN (row.payload->>'percent')::smallint END,
       CASE WHEN row.payload->>'discount_type'='fixed_amount' THEN round((row.payload->>'amount')::numeric*$3)::bigint END,
       CASE WHEN COALESCE(NULLIF(row.payload->>'max_amount','')::numeric,0)>0 THEN round((row.payload->>'max_amount')::numeric*$3)::bigint END,
       round(COALESCE(NULLIF(row.payload->>'minimum_order','')::numeric,0)*$3)::bigint,
       (row.payload->>'count')::integer,
       COALESCE(NULLIF(row.payload->>'for_first_purchase','')::integer,0)<>0,
       COALESCE(NULLIF(row.payload->>'private','')::integer,0)<>0,
       COALESCE(to_timestamp(NULLIF(row.payload->>'created_at','')::double precision),$2::timestamptz),
       to_timestamp((row.payload->>'expired_at')::double precision),
       COALESCE(to_timestamp(NULLIF(row.payload->>'created_at','')::double precision),$2::timestamptz),
       $2::timestamptz
FROM migration.active_source_rows row
JOIN identity.accounts creator ON creator.legacy_id=(row.payload->>'creator_id')::bigint
WHERE row.run_id=$1::uuid AND row.table_name='discounts'
ON CONFLICT(legacy_id) DO UPDATE SET
    creator_account_id=EXCLUDED.creator_account_id,title=EXCLUDED.title,code=EXCLUDED.code,status=EXCLUDED.status,
    discount_type=EXCLUDED.discount_type,source=EXCLUDED.source,user_scope=EXCLUDED.user_scope,currency=EXCLUDED.currency,
    percent=EXCLUDED.percent,amount_minor=EXCLUDED.amount_minor,max_amount_minor=EXCLUDED.max_amount_minor,
    minimum_order_minor=EXCLUDED.minimum_order_minor,usage_limit=EXCLUDED.usage_limit,
    first_purchase_only=EXCLUDED.first_purchase_only,private=EXCLUDED.private,starts_at=EXCLUDED.starts_at,
    expires_at=EXCLUDED.expires_at,updated_at=EXCLUDED.updated_at`, runID, generatedAt, factor, currency); err != nil {
		return fmt.Errorf("import legacy discount codes: %w", err)
	}

	if _, err := tx.Exec(ctx, `
INSERT INTO migration.id_map(run_id,domain,source_table,source_key,target_schema,target_table,target_id)
SELECT $1::uuid,'commerce','discounts',legacy_id::text,'commerce','discount_codes',id
FROM commerce.discount_codes WHERE legacy_id IS NOT NULL
ON CONFLICT(run_id,source_table,source_key) DO UPDATE SET
    target_schema=EXCLUDED.target_schema,target_table=EXCLUDED.target_table,target_id=EXCLUDED.target_id`, runID); err != nil {
		return fmt.Errorf("map legacy discount codes: %w", err)
	}

	if _, err := tx.Exec(ctx, `DELETE FROM commerce.discount_code_courses relation
USING commerce.discount_codes discount
WHERE relation.discount_code_id=discount.id AND discount.legacy_id IS NOT NULL`); err != nil {
		return fmt.Errorf("reset legacy discount course relations: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO commerce.discount_code_courses(discount_code_id,course_id,created_at)
SELECT discount.id,course.id,COALESCE(to_timestamp(NULLIF(row.payload->>'created_at','')::double precision),$2::timestamptz)
FROM migration.active_source_rows row
JOIN commerce.discount_codes discount ON discount.legacy_id=(row.payload->>'discount_id')::bigint
JOIN learning.courses course ON course.legacy_id=(row.payload->>'course_id')::bigint
WHERE row.run_id=$1::uuid AND row.table_name='discount_courses'
ON CONFLICT DO NOTHING`, runID, generatedAt); err != nil {
		return fmt.Errorf("import legacy discount course relations: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM commerce.discount_code_accounts relation
USING commerce.discount_codes discount
WHERE relation.discount_code_id=discount.id AND discount.legacy_id IS NOT NULL`); err != nil {
		return fmt.Errorf("reset legacy discount account relations: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO commerce.discount_code_accounts(discount_code_id,account_id,created_at)
SELECT discount.id,account.id,COALESCE(to_timestamp(NULLIF(row.payload->>'created_at','')::double precision),$2::timestamptz)
FROM migration.active_source_rows row
JOIN commerce.discount_codes discount ON discount.legacy_id=(row.payload->>'discount_id')::bigint
JOIN identity.accounts account ON account.legacy_id=(row.payload->>'user_id')::bigint
WHERE row.run_id=$1::uuid AND row.table_name='discount_users'
ON CONFLICT DO NOTHING`, runID, generatedAt); err != nil {
		return fmt.Errorf("import legacy discount account relations: %w", err)
	}

	checks := []struct {
		name, sourceTable, targetTable, expectedSQL, actualSQL string
	}{
		{"legacy_discount_codes_count", "discounts", "commerce.discount_codes", `SELECT count(*)::int FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='discounts'`, `SELECT count(*)::int FROM commerce.discount_codes WHERE legacy_id IS NOT NULL`},
		{"legacy_discount_course_relations_count", "discount_courses", "commerce.discount_code_courses", `SELECT count(*)::int FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='discount_courses'`, `SELECT count(*)::int FROM commerce.discount_code_courses relation JOIN commerce.discount_codes discount ON discount.id=relation.discount_code_id WHERE discount.legacy_id IS NOT NULL`},
		{"legacy_discount_account_relations_count", "discount_users", "commerce.discount_code_accounts", `SELECT count(*)::int FROM migration.active_source_rows WHERE run_id=$1::uuid AND table_name='discount_users'`, `SELECT count(*)::int FROM commerce.discount_code_accounts relation JOIN commerce.discount_codes discount ON discount.id=relation.discount_code_id WHERE discount.legacy_id IS NOT NULL`},
	}
	for _, check := range checks {
		var expected, actual int
		if err := tx.QueryRow(ctx, check.expectedSQL, runID).Scan(&expected); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, check.actualSQL).Scan(&actual); err != nil {
			return err
		}
		passed := expected == actual
		if _, err := tx.Exec(ctx, `DELETE FROM migration.reconciliation_results WHERE run_id=$1::uuid AND domain='commerce' AND check_name=$2`, runID, check.name); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO migration.reconciliation_results(run_id,domain,check_name,source_table,target_table,expected_value,actual_value,passed,details) VALUES($1::uuid,'commerce',$2,$3,$4,jsonb_build_object('rows',$5::int),jsonb_build_object('rows',$6::int),$7,jsonb_build_object('currency',$8::text,'minor_factor',$9::bigint,'unsupported_sources',0))`, runID, check.name, check.sourceTable, check.targetTable, expected, actual, passed, currency, factor); err != nil {
			return err
		}
		if !passed {
			return fmt.Errorf("commerce reconciliation failed for %s: source=%d target=%d", check.sourceTable, expected, actual)
		}
	}
	return nil
}

func sourceCurrencyFactor(currency string) (int64, bool) {
	// The authoritative snapshot declares USD. Additional currencies are added
	// only after their historical precision has been reviewed explicitly.
	if strings.EqualFold(strings.TrimSpace(currency), "USD") {
		return 100, true
	}
	return 0, false
}
