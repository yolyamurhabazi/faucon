-- +goose Up
-- Runtime financial rows remain immutable. This predicate only permits local
-- proof cleanup for an unmistakable QA order and is never used by the API.
CREATE OR REPLACE FUNCTION commerce.qa_ledger_cleanup_allowed(target_transaction uuid)
RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT current_setting('lms.allow_ledger_maintenance',true)='true'
       AND (
            current_database() LIKE '%\_test' ESCAPE '\'
            OR EXISTS (
                SELECT 1
                FROM commerce.ledger_transactions transaction_value
                JOIN commerce.orders order_value ON transaction_value.source_type='commerce_order' AND order_value.id=transaction_value.source_id
                JOIN identity.accounts buyer ON buyer.id=order_value.account_id
                WHERE transaction_value.id=target_transaction
                  AND buyer.email LIKE 'payment-learner-%@example.test'
                  AND NOT EXISTS (
                      SELECT 1 FROM commerce.order_items item
                      JOIN learning.courses course ON course.id=item.course_id
                      WHERE item.order_id=order_value.id AND course.slug NOT LIKE 'qa-offline-payment-%'
                  )
            )
       )
$$;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION commerce.guard_ledger_entry_mutation()
RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE transaction_status varchar(16);
DECLARE target_transaction uuid;
BEGIN
    target_transaction=CASE WHEN TG_OP='DELETE' THEN OLD.transaction_id ELSE NEW.transaction_id END;
    IF TG_OP='DELETE' AND commerce.qa_ledger_cleanup_allowed(target_transaction) THEN
        RETURN OLD;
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

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION commerce.guard_ledger_transaction_mutation()
RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE debit_total numeric;
DECLARE credit_total numeric;
DECLARE entry_count integer;
BEGIN
    IF TG_OP='DELETE' AND commerce.qa_ledger_cleanup_allowed(OLD.id) THEN
        RETURN OLD;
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

REVOKE ALL ON FUNCTION commerce.qa_ledger_cleanup_allowed(uuid) FROM PUBLIC;

-- +goose Down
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

GRANT EXECUTE ON FUNCTION commerce.qa_ledger_cleanup_allowed(uuid) TO PUBLIC;
DROP FUNCTION IF EXISTS commerce.qa_ledger_cleanup_allowed(uuid);
