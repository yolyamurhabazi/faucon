-- +goose Up
CREATE TABLE commerce.discount_codes (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    creator_account_id uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    title varchar(160) NOT NULL,
    code varchar(64) NOT NULL,
    status varchar(16) NOT NULL DEFAULT 'active',
    discount_type varchar(24) NOT NULL,
    source varchar(24) NOT NULL DEFAULT 'all',
    user_scope varchar(24) NOT NULL DEFAULT 'all_users',
    percent smallint,
    amount_minor bigint,
    max_amount_minor bigint,
    minimum_order_minor bigint NOT NULL DEFAULT 0,
    usage_limit integer NOT NULL DEFAULT 1,
    first_purchase_only boolean NOT NULL DEFAULT false,
    private boolean NOT NULL DEFAULT false,
    starts_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT commerce_discount_code_title_not_blank CHECK (btrim(title) <> ''),
    CONSTRAINT commerce_discount_code_code_valid CHECK (code ~ '^[A-Za-z0-9][A-Za-z0-9_-]{2,63}$'),
    CONSTRAINT commerce_discount_code_status_valid CHECK (status IN ('active','inactive')),
    CONSTRAINT commerce_discount_code_type_valid CHECK (discount_type IN ('percentage','fixed_amount')),
    CONSTRAINT commerce_discount_code_source_valid CHECK (source IN ('all','course')),
    CONSTRAINT commerce_discount_code_user_scope_valid CHECK (user_scope IN ('all_users','special_users')),
    CONSTRAINT commerce_discount_code_value_valid CHECK (
        (discount_type='percentage' AND percent BETWEEN 1 AND 100 AND amount_minor IS NULL)
        OR (discount_type='fixed_amount' AND amount_minor > 0 AND percent IS NULL)
    ),
    CONSTRAINT commerce_discount_code_amounts_valid CHECK (
        (max_amount_minor IS NULL OR max_amount_minor > 0)
        AND minimum_order_minor >= 0
        AND usage_limit > 0
    ),
    CONSTRAINT commerce_discount_code_dates_valid CHECK (expires_at > starts_at)
);

CREATE UNIQUE INDEX commerce_discount_codes_code_unique_idx
    ON commerce.discount_codes(lower(code));
CREATE INDEX commerce_discount_codes_active_window_idx
    ON commerce.discount_codes(starts_at,expires_at,id)
    WHERE status='active';

CREATE TABLE commerce.discount_code_courses (
    discount_code_id uuid NOT NULL REFERENCES commerce.discount_codes(id) ON DELETE CASCADE,
    course_id uuid NOT NULL REFERENCES learning.courses(id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY(discount_code_id,course_id)
);

CREATE INDEX commerce_discount_code_courses_course_idx
    ON commerce.discount_code_courses(course_id,discount_code_id);

CREATE TABLE commerce.discount_code_accounts (
    discount_code_id uuid NOT NULL REFERENCES commerce.discount_codes(id) ON DELETE CASCADE,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY(discount_code_id,account_id)
);

ALTER TABLE commerce.orders
    ADD COLUMN discount_code_id uuid REFERENCES commerce.discount_codes(id) ON DELETE RESTRICT,
    ADD COLUMN discount_code_snapshot varchar(64);

ALTER TABLE commerce.order_items
    ADD COLUMN discount_code_id uuid REFERENCES commerce.discount_codes(id) ON DELETE RESTRICT;

CREATE TABLE commerce.discount_redemptions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    discount_code_id uuid NOT NULL REFERENCES commerce.discount_codes(id) ON DELETE RESTRICT,
    order_id uuid NOT NULL REFERENCES commerce.orders(id) ON DELETE RESTRICT,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    status varchar(16) NOT NULL DEFAULT 'reserved',
    discount_minor bigint NOT NULL,
    reserved_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    captured_at timestamptz,
    released_at timestamptz,
    refunded_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT commerce_discount_redemption_status_valid CHECK (status IN ('reserved','captured','released','refunded')),
    CONSTRAINT commerce_discount_redemption_amount_positive CHECK (discount_minor > 0),
    CONSTRAINT commerce_discount_redemption_dates_consistent CHECK (
        (status='reserved' AND captured_at IS NULL AND released_at IS NULL AND refunded_at IS NULL)
        OR (status='captured' AND captured_at IS NOT NULL AND released_at IS NULL AND refunded_at IS NULL)
        OR (status='released' AND released_at IS NOT NULL AND captured_at IS NULL AND refunded_at IS NULL)
        OR (status='refunded' AND captured_at IS NOT NULL AND refunded_at IS NOT NULL AND released_at IS NULL)
    ),
    CONSTRAINT commerce_discount_redemption_order_unique UNIQUE(order_id)
);

CREATE INDEX commerce_discount_redemptions_capacity_idx
    ON commerce.discount_redemptions(discount_code_id,status,reserved_at,order_id);
CREATE INDEX commerce_discount_redemptions_account_idx
    ON commerce.discount_redemptions(account_id,status,created_at DESC,id);

REVOKE ALL ON commerce.discount_codes, commerce.discount_code_courses,
    commerce.discount_code_accounts, commerce.discount_redemptions FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS commerce.discount_redemptions;
ALTER TABLE commerce.order_items DROP COLUMN IF EXISTS discount_code_id;
ALTER TABLE commerce.orders
    DROP COLUMN IF EXISTS discount_code_snapshot,
    DROP COLUMN IF EXISTS discount_code_id;
DROP TABLE IF EXISTS commerce.discount_code_accounts;
DROP TABLE IF EXISTS commerce.discount_code_courses;
DROP TABLE IF EXISTS commerce.discount_codes;
