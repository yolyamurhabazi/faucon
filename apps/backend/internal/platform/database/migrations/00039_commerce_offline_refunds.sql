-- +goose Up
ALTER TABLE commerce.orders ADD COLUMN refunded_at timestamptz;
ALTER TABLE commerce.orders
    ADD CONSTRAINT commerce_order_refunded_consistent CHECK ((status='refunded' AND refunded_at IS NOT NULL) OR status<>'refunded');

ALTER TABLE commerce.offline_payment_requests DROP CONSTRAINT commerce_offline_request_status_valid;
ALTER TABLE commerce.offline_payment_requests DROP CONSTRAINT commerce_offline_request_review_consistent;
ALTER TABLE commerce.offline_payment_requests
    ADD CONSTRAINT commerce_offline_request_status_valid CHECK (status IN ('submitted','approved','rejected','refunded')),
    ADD CONSTRAINT commerce_offline_request_review_consistent CHECK (
        (status='submitted' AND reviewed_by IS NULL AND reviewed_at IS NULL)
        OR (status IN ('approved','rejected','refunded') AND reviewed_by IS NOT NULL AND reviewed_at IS NOT NULL)
    );

CREATE TABLE commerce.refunds (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id uuid NOT NULL UNIQUE REFERENCES commerce.orders(id) ON DELETE RESTRICT,
    payment_attempt_id uuid NOT NULL UNIQUE REFERENCES commerce.payment_attempts(id) ON DELETE RESTRICT,
    original_transaction_id uuid NOT NULL UNIQUE REFERENCES commerce.ledger_transactions(id) ON DELETE RESTRICT,
    reversal_transaction_id uuid NOT NULL UNIQUE REFERENCES commerce.ledger_transactions(id) ON DELETE RESTRICT,
    created_by uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    method varchar(32) NOT NULL,
    external_reference varchar(128) NOT NULL,
    reason text NOT NULL,
    amount_minor bigint NOT NULL CHECK (amount_minor>0),
    currency char(3) NOT NULL,
    status varchar(16) NOT NULL DEFAULT 'completed',
    refunded_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT commerce_refund_method_valid CHECK (method IN ('offline')),
    CONSTRAINT commerce_refund_reference_not_blank CHECK (btrim(external_reference)<>''),
    CONSTRAINT commerce_refund_reason_length CHECK (length(btrim(reason)) BETWEEN 3 AND 1000),
    CONSTRAINT commerce_refund_currency_upper CHECK (currency=upper(currency)),
    CONSTRAINT commerce_refund_status_valid CHECK (status='completed')
);

CREATE UNIQUE INDEX commerce_refunds_method_reference_idx
    ON commerce.refunds(method,lower(external_reference));
CREATE INDEX commerce_refunds_created_idx
    ON commerce.refunds(refunded_at DESC,id DESC);

COMMENT ON TABLE commerce.refunds IS
    'Completed external refunds only. The reversal journal is authoritative; browser redirects never create rows here.';
COMMENT ON COLUMN commerce.refunds.external_reference IS
    'Private refund evidence excluded from audit and outbox payloads.';

REVOKE ALL ON commerce.refunds FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS commerce.refunds;
ALTER TABLE commerce.offline_payment_requests DROP CONSTRAINT commerce_offline_request_review_consistent;
ALTER TABLE commerce.offline_payment_requests DROP CONSTRAINT commerce_offline_request_status_valid;
ALTER TABLE commerce.offline_payment_requests
    ADD CONSTRAINT commerce_offline_request_status_valid CHECK (status IN ('submitted','approved','rejected')),
    ADD CONSTRAINT commerce_offline_request_review_consistent CHECK (
        (status='submitted' AND reviewed_by IS NULL AND reviewed_at IS NULL)
        OR (status IN ('approved','rejected') AND reviewed_by IS NOT NULL AND reviewed_at IS NOT NULL)
    );
ALTER TABLE commerce.orders DROP CONSTRAINT IF EXISTS commerce_order_refunded_consistent;
ALTER TABLE commerce.orders DROP COLUMN IF EXISTS refunded_at;
