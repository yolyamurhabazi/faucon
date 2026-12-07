-- +goose Up
CREATE TABLE commerce.ledger_accounts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    account_key varchar(220) NOT NULL UNIQUE,
    owner_account_id uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    account_type varchar(24) NOT NULL,
    purpose varchar(48) NOT NULL,
    currency char(3) NOT NULL,
    status varchar(16) NOT NULL DEFAULT 'active',
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT commerce_ledger_account_key_not_blank CHECK (btrim(account_key) <> ''),
    CONSTRAINT commerce_ledger_account_type_valid CHECK (account_type IN ('asset','liability','revenue','expense','equity')),
    CONSTRAINT commerce_ledger_account_purpose_valid CHECK (purpose IN ('offline_clearing','seller_payable','tax_payable','platform_revenue','refund_liability','buyer_wallet')),
    CONSTRAINT commerce_ledger_account_currency_upper CHECK (currency = upper(currency)),
    CONSTRAINT commerce_ledger_account_status_valid CHECK (status IN ('active','closed'))
);

CREATE INDEX commerce_ledger_accounts_owner_currency_idx
    ON commerce.ledger_accounts(owner_account_id,currency,purpose,id);

CREATE TABLE commerce.ledger_transactions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    source_type varchar(48) NOT NULL,
    source_id uuid NOT NULL,
    event_type varchar(48) NOT NULL,
    currency char(3) NOT NULL,
    status varchar(16) NOT NULL DEFAULT 'draft',
    reversal_of uuid REFERENCES commerce.ledger_transactions(id) ON DELETE RESTRICT,
    created_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    idempotency_key uuid,
    safe_metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
    effective_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    posted_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT commerce_ledger_transaction_source_not_blank CHECK (btrim(source_type) <> '' AND btrim(event_type) <> ''),
    CONSTRAINT commerce_ledger_transaction_currency_upper CHECK (currency = upper(currency)),
    CONSTRAINT commerce_ledger_transaction_status_valid CHECK (status IN ('draft','posted')),
    CONSTRAINT commerce_ledger_transaction_metadata_object CHECK (jsonb_typeof(safe_metadata) = 'object'),
    CONSTRAINT commerce_ledger_transaction_posted_consistent CHECK ((status='posted' AND posted_at IS NOT NULL) OR (status='draft' AND posted_at IS NULL)),
    CONSTRAINT commerce_ledger_transaction_source_unique UNIQUE(source_type,source_id,event_type),
    CONSTRAINT commerce_ledger_transaction_idempotency_unique UNIQUE(idempotency_key)
);

CREATE INDEX commerce_ledger_transactions_effective_idx
    ON commerce.ledger_transactions(effective_at DESC,id DESC);
CREATE INDEX commerce_ledger_transactions_reversal_idx
    ON commerce.ledger_transactions(reversal_of)
    WHERE reversal_of IS NOT NULL;

CREATE TABLE commerce.ledger_entries (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    transaction_id uuid NOT NULL REFERENCES commerce.ledger_transactions(id) ON DELETE RESTRICT,
    ledger_account_id uuid NOT NULL REFERENCES commerce.ledger_accounts(id) ON DELETE RESTRICT,
    sequence smallint NOT NULL,
    side varchar(8) NOT NULL,
    amount_minor bigint NOT NULL,
    memo varchar(240),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT commerce_ledger_entry_sequence_positive CHECK (sequence > 0),
    CONSTRAINT commerce_ledger_entry_side_valid CHECK (side IN ('debit','credit')),
    CONSTRAINT commerce_ledger_entry_amount_positive CHECK (amount_minor > 0),
    CONSTRAINT commerce_ledger_entry_sequence_unique UNIQUE(transaction_id,sequence)
);

CREATE INDEX commerce_ledger_entries_account_created_idx
    ON commerce.ledger_entries(ledger_account_id,created_at DESC,id DESC);

CREATE TABLE commerce.sales (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    order_id uuid REFERENCES commerce.orders(id) ON DELETE RESTRICT,
    order_item_id uuid REFERENCES commerce.order_items(id) ON DELETE RESTRICT,
    payment_attempt_id uuid REFERENCES commerce.payment_attempts(id) ON DELETE RESTRICT,
    ledger_transaction_id uuid REFERENCES commerce.ledger_transactions(id) ON DELETE RESTRICT,
    buyer_account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    seller_account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    course_id uuid REFERENCES learning.courses(id) ON DELETE RESTRICT,
    item_kind varchar(32) NOT NULL,
    payment_method varchar(48) NOT NULL,
    status varchar(16) NOT NULL DEFAULT 'active',
    currency char(3) NOT NULL,
    amount_minor bigint NOT NULL,
    discount_minor bigint NOT NULL DEFAULT 0,
    tax_minor bigint NOT NULL DEFAULT 0,
    commission_minor bigint NOT NULL DEFAULT 0,
    total_minor bigint NOT NULL,
    seller_net_minor bigint NOT NULL,
    access_granted boolean NOT NULL DEFAULT true,
    sold_at timestamptz NOT NULL,
    refunded_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT commerce_sale_item_kind_valid CHECK (item_kind IN ('course')),
    CONSTRAINT commerce_sale_status_valid CHECK (status IN ('active','refunded')),
    CONSTRAINT commerce_sale_currency_upper CHECK (currency=upper(currency)),
    CONSTRAINT commerce_sale_amounts_non_negative CHECK (amount_minor>=0 AND discount_minor>=0 AND tax_minor>=0 AND commission_minor>=0 AND total_minor>=0 AND seller_net_minor>=0),
    CONSTRAINT commerce_sale_totals_consistent CHECK (discount_minor<=amount_minor AND total_minor=amount_minor-discount_minor+tax_minor AND seller_net_minor=total_minor-tax_minor-commission_minor),
    CONSTRAINT commerce_sale_refund_consistent CHECK ((status='refunded' AND refunded_at IS NOT NULL) OR (status='active' AND refunded_at IS NULL))
);

CREATE UNIQUE INDEX commerce_sales_order_item_unique_idx
    ON commerce.sales(order_item_id)
    WHERE order_item_id IS NOT NULL;
CREATE INDEX commerce_sales_buyer_sold_idx
    ON commerce.sales(buyer_account_id,sold_at DESC,id DESC);
CREATE INDEX commerce_sales_seller_sold_idx
    ON commerce.sales(seller_account_id,sold_at DESC,id DESC);
CREATE INDEX commerce_sales_course_sold_idx
    ON commerce.sales(course_id,sold_at DESC,id DESC)
    WHERE course_id IS NOT NULL;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION commerce.guard_ledger_entry_mutation()
RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE transaction_status varchar(16);
BEGIN
    IF current_database() LIKE '%\_test' ESCAPE '\' AND current_setting('lms.allow_ledger_maintenance',true)='true' THEN
        RETURN CASE WHEN TG_OP='DELETE' THEN OLD ELSE NEW END;
    END IF;
    IF TG_OP='INSERT' THEN
        SELECT status INTO transaction_status FROM commerce.ledger_transactions WHERE id=NEW.transaction_id;
        IF transaction_status IS DISTINCT FROM 'draft' THEN
            RAISE EXCEPTION 'ledger entries can only be appended to draft transactions' USING ERRCODE='23514';
        END IF;
        RETURN NEW;
    END IF;
    RAISE EXCEPTION 'ledger entries are immutable' USING ERRCODE='23514';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER commerce_ledger_entries_immutable
BEFORE INSERT OR UPDATE OR DELETE ON commerce.ledger_entries
FOR EACH ROW EXECUTE FUNCTION commerce.guard_ledger_entry_mutation();

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION commerce.guard_ledger_transaction_mutation()
RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE debit_total numeric;
DECLARE credit_total numeric;
DECLARE entry_count integer;
BEGIN
    IF current_database() LIKE '%\_test' ESCAPE '\' AND current_setting('lms.allow_ledger_maintenance',true)='true' THEN
        RETURN CASE WHEN TG_OP='DELETE' THEN OLD ELSE NEW END;
    END IF;
    IF TG_OP='DELETE' THEN
        RAISE EXCEPTION 'ledger transactions are immutable' USING ERRCODE='23514';
    END IF;
    IF OLD.status='draft' AND NEW.status='posted'
       AND NEW.source_type=OLD.source_type AND NEW.source_id=OLD.source_id
       AND NEW.event_type=OLD.event_type AND NEW.currency=OLD.currency
       AND NEW.reversal_of IS NOT DISTINCT FROM OLD.reversal_of
       AND NEW.created_by IS NOT DISTINCT FROM OLD.created_by
       AND NEW.idempotency_key IS NOT DISTINCT FROM OLD.idempotency_key
       AND NEW.safe_metadata=OLD.safe_metadata
       AND NEW.effective_at=OLD.effective_at THEN
        SELECT count(*)::integer,
               COALESCE(sum(amount_minor) FILTER (WHERE side='debit'),0),
               COALESCE(sum(amount_minor) FILTER (WHERE side='credit'),0)
          INTO entry_count,debit_total,credit_total
          FROM commerce.ledger_entries WHERE transaction_id=OLD.id;
        IF entry_count<2 OR debit_total<>credit_total THEN
            RAISE EXCEPTION 'posted ledger transaction must contain balanced debit and credit entries' USING ERRCODE='23514';
        END IF;
        IF NEW.posted_at IS NULL THEN
            NEW.posted_at=CURRENT_TIMESTAMP;
        END IF;
        RETURN NEW;
    END IF;
    RAISE EXCEPTION 'ledger transaction mutation is not allowed' USING ERRCODE='23514';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER commerce_ledger_transactions_immutable
BEFORE UPDATE OR DELETE ON commerce.ledger_transactions
FOR EACH ROW EXECUTE FUNCTION commerce.guard_ledger_transaction_mutation();

COMMENT ON TABLE commerce.ledger_transactions IS
    'Append-only financial journal. A transaction becomes immutable after its balanced entries are posted.';
COMMENT ON TABLE commerce.ledger_entries IS
    'Strict positive debit/credit entries. Currency is inherited from the parent transaction and account.';
COMMENT ON TABLE commerce.sales IS
    'Auditable sale projection. Financial truth remains the balanced append-only ledger.';

REVOKE ALL ON commerce.ledger_accounts,commerce.ledger_transactions,commerce.ledger_entries,commerce.sales FROM PUBLIC;

-- +goose Down
DROP TRIGGER IF EXISTS commerce_ledger_transactions_immutable ON commerce.ledger_transactions;
DROP TRIGGER IF EXISTS commerce_ledger_entries_immutable ON commerce.ledger_entries;
DROP FUNCTION IF EXISTS commerce.guard_ledger_transaction_mutation();
DROP FUNCTION IF EXISTS commerce.guard_ledger_entry_mutation();
DROP TABLE IF EXISTS commerce.sales;
DROP TABLE IF EXISTS commerce.ledger_entries;
DROP TABLE IF EXISTS commerce.ledger_transactions;
DROP TABLE IF EXISTS commerce.ledger_accounts;
