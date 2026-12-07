-- +goose Up
CREATE TABLE commerce.offline_payment_accounts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    logo_path text,
    currency char(3),
    account_details jsonb NOT NULL DEFAULT '{}'::jsonb,
    status varchar(16) NOT NULL DEFAULT 'active',
    created_by uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT commerce_offline_account_currency_upper CHECK (currency IS NULL OR currency=upper(currency)),
    CONSTRAINT commerce_offline_account_details_object CHECK (jsonb_typeof(account_details)='object'),
    CONSTRAINT commerce_offline_account_status_valid CHECK (status IN ('active','inactive'))
);

CREATE TABLE commerce.offline_payment_account_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    account_id uuid NOT NULL REFERENCES commerce.offline_payment_accounts(id) ON DELETE CASCADE,
    locale varchar(12) NOT NULL,
    title varchar(160) NOT NULL,
    instructions text,
    CONSTRAINT commerce_offline_account_translation_title_not_blank CHECK (btrim(title)<>''),
    UNIQUE(account_id,locale)
);

CREATE INDEX commerce_offline_accounts_status_currency_idx
    ON commerce.offline_payment_accounts(status,currency,id);
CREATE INDEX commerce_offline_account_translations_locale_idx
    ON commerce.offline_payment_account_translations(locale,account_id);

CREATE TABLE commerce.offline_payment_requests (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    order_id uuid NOT NULL REFERENCES commerce.orders(id) ON DELETE RESTRICT,
    payment_attempt_id uuid NOT NULL UNIQUE REFERENCES commerce.payment_attempts(id) ON DELETE RESTRICT,
    offline_account_id uuid NOT NULL REFERENCES commerce.offline_payment_accounts(id) ON DELETE RESTRICT,
    payer_account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    reference_number varchar(128) NOT NULL,
    paid_at timestamptz NOT NULL,
    attachment_path text,
    status varchar(16) NOT NULL DEFAULT 'submitted',
    rejection_reason text,
    reviewed_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    reviewed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT commerce_offline_request_reference_not_blank CHECK (btrim(reference_number)<>''),
    CONSTRAINT commerce_offline_request_status_valid CHECK (status IN ('submitted','approved','rejected')),
    CONSTRAINT commerce_offline_request_rejection_reason_length CHECK (rejection_reason IS NULL OR length(rejection_reason)<=1000),
    CONSTRAINT commerce_offline_request_review_consistent CHECK (
        (status='submitted' AND reviewed_by IS NULL AND reviewed_at IS NULL)
        OR (status IN ('approved','rejected') AND reviewed_by IS NOT NULL AND reviewed_at IS NOT NULL)
    )
);

CREATE UNIQUE INDEX commerce_offline_requests_one_submitted_order_idx
    ON commerce.offline_payment_requests(order_id)
    WHERE status='submitted';
CREATE INDEX commerce_offline_requests_admin_queue_idx
    ON commerce.offline_payment_requests(status,created_at,id);
CREATE INDEX commerce_offline_requests_payer_idx
    ON commerce.offline_payment_requests(payer_account_id,created_at DESC,id);

COMMENT ON TABLE commerce.offline_payment_requests IS
    'Manual payment evidence. Only an authorized review transaction may capture the attempt, pay the order and grant learning access.';
COMMENT ON COLUMN commerce.offline_payment_requests.reference_number IS
    'Private payer evidence, excluded from audit and outbox payloads.';
COMMENT ON COLUMN commerce.offline_payment_requests.attachment_path IS
    'Private object key served only through an authorized download controller.';

REVOKE ALL ON commerce.offline_payment_accounts,commerce.offline_payment_account_translations,commerce.offline_payment_requests FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS commerce.offline_payment_requests;
DROP TABLE IF EXISTS commerce.offline_payment_account_translations;
DROP TABLE IF EXISTS commerce.offline_payment_accounts;
