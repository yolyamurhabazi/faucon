-- +goose Up
CREATE TABLE commerce.payment_reconciliation_runs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    provider varchar(64) NOT NULL,
    statement_reference varchar(191) NOT NULL,
    period_start timestamptz NOT NULL,
    period_end timestamptz NOT NULL,
    currency char(3) NOT NULL,
    status varchar(24) NOT NULL,
    statement_count integer NOT NULL CHECK(statement_count >= 0),
    internal_count integer NOT NULL CHECK(internal_count >= 0),
    matched_count integer NOT NULL CHECK(matched_count >= 0),
    discrepancy_count integer NOT NULL CHECK(discrepancy_count >= 0),
    statement_total_minor bigint NOT NULL CHECK(statement_total_minor >= 0),
    internal_total_minor bigint NOT NULL CHECK(internal_total_minor >= 0),
    statement_hash char(64) NOT NULL,
    created_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    idempotency_key uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT commerce_payment_reconciliation_provider_reference_unique UNIQUE(provider,statement_reference),
    CONSTRAINT commerce_payment_reconciliation_idempotency_unique UNIQUE(idempotency_key),
    CONSTRAINT commerce_payment_reconciliation_period_valid CHECK(period_end > period_start AND period_end-period_start <= INTERVAL '32 days'),
    CONSTRAINT commerce_payment_reconciliation_currency_upper CHECK(currency=upper(currency)),
    CONSTRAINT commerce_payment_reconciliation_status_valid CHECK(status IN ('balanced','review_required')),
    CONSTRAINT commerce_payment_reconciliation_counts_valid CHECK(matched_count <= statement_count AND matched_count <= internal_count)
);

CREATE TABLE commerce.payment_reconciliation_lines (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id uuid NOT NULL REFERENCES commerce.payment_reconciliation_runs(id) ON DELETE RESTRICT,
    provider_reference varchar(191) NOT NULL,
    source varchar(16) NOT NULL,
    result varchar(32) NOT NULL,
    statement_status varchar(16),
    internal_status varchar(16),
    statement_amount_minor bigint,
    internal_amount_minor bigint,
    currency char(3) NOT NULL,
    payment_attempt_id uuid REFERENCES commerce.payment_attempts(id) ON DELETE RESTRICT,
    order_id uuid REFERENCES commerce.orders(id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT commerce_payment_reconciliation_line_unique UNIQUE(run_id,provider_reference),
    CONSTRAINT commerce_payment_reconciliation_line_source_valid CHECK(source IN ('statement','internal')),
    CONSTRAINT commerce_payment_reconciliation_line_result_valid CHECK(result IN ('matched','missing_internal','missing_provider','amount_mismatch','status_mismatch','currency_mismatch')),
    CONSTRAINT commerce_payment_reconciliation_line_amount_valid CHECK((statement_amount_minor IS NULL OR statement_amount_minor >= 0) AND (internal_amount_minor IS NULL OR internal_amount_minor >= 0)),
    CONSTRAINT commerce_payment_reconciliation_line_currency_upper CHECK(currency=upper(currency))
);

CREATE INDEX commerce_payment_reconciliation_runs_created_idx ON commerce.payment_reconciliation_runs(created_at DESC,id DESC);
CREATE INDEX commerce_payment_reconciliation_lines_result_idx ON commerce.payment_reconciliation_lines(run_id,result,provider_reference);

-- Reconciliation snapshots are evidence, not mutable workflow rows. A narrow
-- test-only escape hatch keeps integration test cleanup possible without ever
-- weakening production databases.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION commerce.guard_payment_reconciliation_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF current_database() LIKE '%\_test' ESCAPE '\'
       AND current_setting('lms.allow_payment_reconciliation_maintenance',true)='true' THEN
        IF TG_OP='DELETE' THEN
            RETURN OLD;
        END IF;
        RETURN NEW;
    END IF;

    RAISE EXCEPTION 'payment reconciliation snapshots are immutable' USING ERRCODE='23514';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER commerce_payment_reconciliation_runs_immutable
BEFORE UPDATE OR DELETE ON commerce.payment_reconciliation_runs
FOR EACH ROW EXECUTE FUNCTION commerce.guard_payment_reconciliation_mutation();

CREATE TRIGGER commerce_payment_reconciliation_lines_immutable
BEFORE UPDATE OR DELETE ON commerce.payment_reconciliation_lines
FOR EACH ROW EXECUTE FUNCTION commerce.guard_payment_reconciliation_mutation();

COMMENT ON TABLE commerce.payment_reconciliation_runs IS 'Instantané immuable de comparaison entre un relevé prestataire et les tentatives internes; aucune transition financière automatique.';
REVOKE ALL ON commerce.payment_reconciliation_runs,commerce.payment_reconciliation_lines FROM PUBLIC;

-- +goose Down
DROP TRIGGER IF EXISTS commerce_payment_reconciliation_lines_immutable ON commerce.payment_reconciliation_lines;
DROP TRIGGER IF EXISTS commerce_payment_reconciliation_runs_immutable ON commerce.payment_reconciliation_runs;
DROP FUNCTION IF EXISTS commerce.guard_payment_reconciliation_mutation();
DROP TABLE IF EXISTS commerce.payment_reconciliation_lines;
DROP TABLE IF EXISTS commerce.payment_reconciliation_runs;
