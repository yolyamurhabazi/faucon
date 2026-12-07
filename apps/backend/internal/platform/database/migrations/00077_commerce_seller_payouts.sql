-- +goose Up
CREATE TABLE commerce.payout_requests (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    seller_account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    ledger_account_id uuid NOT NULL REFERENCES commerce.ledger_accounts(id) ON DELETE RESTRICT,
    completion_transaction_id uuid UNIQUE REFERENCES commerce.ledger_transactions(id) ON DELETE RESTRICT,
    status varchar(16) NOT NULL DEFAULT 'requested',
    currency char(3) NOT NULL,
    amount_minor bigint NOT NULL CHECK(amount_minor > 0),
    destination_label varchar(160) NOT NULL,
    provider varchar(64),
    provider_reference_hash char(64),
    provider_reference_last4 varchar(4),
    rejection_reason varchar(1000),
    requested_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    reviewed_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    reviewed_at timestamptz,
    completed_at timestamptz,
    rejected_at timestamptz,
    request_idempotency_key uuid NOT NULL UNIQUE,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT commerce_payout_status_valid CHECK(status IN ('requested','completed','rejected')),
    CONSTRAINT commerce_payout_currency_upper CHECK(currency=upper(currency)),
    CONSTRAINT commerce_payout_destination_not_blank CHECK(btrim(destination_label)<>''),
    CONSTRAINT commerce_payout_rejection_reason_not_blank CHECK(rejection_reason IS NULL OR btrim(rejection_reason)<>''),
    CONSTRAINT commerce_payout_provider_valid CHECK(provider IS NULL OR provider ~ '^[a-z0-9][a-z0-9_-]{0,63}$'),
    CONSTRAINT commerce_payout_reference_hash_valid CHECK(provider_reference_hash IS NULL OR provider_reference_hash ~ '^[0-9a-f]{64}$'),
    CONSTRAINT commerce_payout_state_consistent CHECK(
        (status='requested' AND reviewed_by IS NULL AND reviewed_at IS NULL AND completed_at IS NULL AND rejected_at IS NULL AND provider IS NULL AND provider_reference_hash IS NULL AND provider_reference_last4 IS NULL AND rejection_reason IS NULL AND completion_transaction_id IS NULL)
        OR
        (status='completed' AND reviewed_by IS NOT NULL AND reviewed_at IS NOT NULL AND completed_at IS NOT NULL AND rejected_at IS NULL AND provider IS NOT NULL AND provider_reference_hash IS NOT NULL AND provider_reference_last4 IS NOT NULL AND rejection_reason IS NULL AND completion_transaction_id IS NOT NULL)
        OR
        (status='rejected' AND reviewed_by IS NOT NULL AND reviewed_at IS NOT NULL AND completed_at IS NULL AND rejected_at IS NOT NULL AND provider IS NULL AND provider_reference_hash IS NULL AND provider_reference_last4 IS NULL AND rejection_reason IS NOT NULL AND completion_transaction_id IS NULL)
    ),
    CONSTRAINT commerce_payout_provider_reference_unique UNIQUE(provider,provider_reference_hash)
);

CREATE INDEX commerce_payout_requests_seller_status_idx ON commerce.payout_requests(seller_account_id,status,requested_at DESC,id DESC);
CREATE INDEX commerce_payout_requests_admin_queue_idx ON commerce.payout_requests(status,requested_at,id);
CREATE INDEX commerce_payout_requests_ledger_pending_idx ON commerce.payout_requests(ledger_account_id,status) WHERE status='requested';

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION commerce.guard_payout_request_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF current_database() LIKE '%\_test' ESCAPE '\'
       AND current_setting('lms.allow_payout_maintenance',true)='true' THEN
        IF TG_OP='DELETE' THEN
            RETURN OLD;
        END IF;
        RETURN NEW;
    END IF;
    IF TG_OP='DELETE' THEN
        RAISE EXCEPTION 'payout evidence cannot be deleted' USING ERRCODE='23514';
    END IF;
    IF OLD.status='requested' AND NEW.status IN ('completed','rejected')
       AND NEW.id=OLD.id
       AND NEW.seller_account_id=OLD.seller_account_id
       AND NEW.ledger_account_id=OLD.ledger_account_id
       AND NEW.currency=OLD.currency
       AND NEW.amount_minor=OLD.amount_minor
       AND NEW.destination_label=OLD.destination_label
       AND NEW.requested_at=OLD.requested_at
       AND NEW.request_idempotency_key=OLD.request_idempotency_key
       AND NEW.created_at=OLD.created_at THEN
        RETURN NEW;
    END IF;
    RAISE EXCEPTION 'payout request mutation is not allowed' USING ERRCODE='23514';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER commerce_payout_requests_guarded
BEFORE UPDATE OR DELETE ON commerce.payout_requests
FOR EACH ROW EXECUTE FUNCTION commerce.guard_payout_request_mutation();

COMMENT ON TABLE commerce.payout_requests IS
    'Seller payout workflow. Completion requires externally confirmed transfer evidence and posts a balanced immutable ledger transaction.';
COMMENT ON COLUMN commerce.payout_requests.provider_reference_hash IS
    'SHA-256 fingerprint used for duplicate prevention; the raw provider reference is deliberately not persisted.';
REVOKE ALL ON commerce.payout_requests FROM PUBLIC;

-- +goose Down
DROP TRIGGER IF EXISTS commerce_payout_requests_guarded ON commerce.payout_requests;
DROP FUNCTION IF EXISTS commerce.guard_payout_request_mutation();
DROP TABLE IF EXISTS commerce.payout_requests;
