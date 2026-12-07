-- +goose Up
CREATE TABLE commerce.orders (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    reference varchar(32) NOT NULL DEFAULT ('FT-' || upper(substr(replace(gen_random_uuid()::text, '-', ''), 1, 12))) UNIQUE,
    status varchar(24) NOT NULL DEFAULT 'pending_payment',
    currency char(3) NOT NULL,
    subtotal_minor bigint NOT NULL CHECK (subtotal_minor >= 0),
    discount_minor bigint NOT NULL DEFAULT 0 CHECK (discount_minor >= 0),
    tax_minor bigint NOT NULL DEFAULT 0 CHECK (tax_minor >= 0),
    total_minor bigint NOT NULL CHECK (total_minor >= 0),
    cart_fingerprint char(64) NOT NULL,
    expires_at timestamptz NOT NULL,
    paid_at timestamptz,
    cancelled_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT commerce_order_status_valid CHECK (status IN ('pending_payment', 'processing', 'paid', 'failed', 'cancelled', 'expired', 'refunded')),
    CONSTRAINT commerce_order_currency_upper CHECK (currency = upper(currency)),
    CONSTRAINT commerce_order_totals_consistent CHECK (discount_minor <= subtotal_minor AND total_minor = subtotal_minor - discount_minor + tax_minor),
    CONSTRAINT commerce_order_paid_consistent CHECK ((status = 'paid' AND paid_at IS NOT NULL) OR status <> 'paid'),
    CONSTRAINT commerce_order_cancelled_consistent CHECK ((status = 'cancelled' AND cancelled_at IS NOT NULL) OR status <> 'cancelled')
);

CREATE UNIQUE INDEX commerce_orders_one_pending_quote_idx
    ON commerce.orders (account_id)
    WHERE status = 'pending_payment';
CREATE INDEX commerce_orders_account_created_idx
    ON commerce.orders (account_id, created_at DESC, id);
CREATE INDEX commerce_orders_pending_expiry_idx
    ON commerce.orders (expires_at, id)
    WHERE status = 'pending_payment';

CREATE TABLE commerce.order_items (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    order_id uuid NOT NULL REFERENCES commerce.orders(id) ON DELETE RESTRICT,
    item_kind varchar(24) NOT NULL DEFAULT 'course',
    course_id uuid NOT NULL REFERENCES learning.courses(id) ON DELETE RESTRICT,
    seller_account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    title_snapshot text NOT NULL,
    quantity integer NOT NULL DEFAULT 1,
    unit_price_minor bigint NOT NULL CHECK (unit_price_minor >= 0),
    subtotal_minor bigint NOT NULL CHECK (subtotal_minor >= 0),
    discount_minor bigint NOT NULL DEFAULT 0 CHECK (discount_minor >= 0),
    tax_minor bigint NOT NULL DEFAULT 0 CHECK (tax_minor >= 0),
    total_minor bigint NOT NULL CHECK (total_minor >= 0),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT commerce_order_item_kind_supported CHECK (item_kind = 'course'),
    CONSTRAINT commerce_order_course_quantity_one CHECK (quantity = 1),
    CONSTRAINT commerce_order_item_totals_consistent CHECK (subtotal_minor = unit_price_minor * quantity AND discount_minor <= subtotal_minor AND total_minor = subtotal_minor - discount_minor + tax_minor),
    CONSTRAINT commerce_order_course_unique UNIQUE (order_id, course_id)
);

CREATE INDEX commerce_order_items_order_idx ON commerce.order_items (order_id, created_at, id);
CREATE INDEX commerce_order_items_course_idx ON commerce.order_items (course_id, order_id);

CREATE TABLE commerce.payment_attempts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id uuid NOT NULL REFERENCES commerce.orders(id) ON DELETE RESTRICT,
    provider varchar(64) NOT NULL,
    provider_reference text,
    status varchar(24) NOT NULL DEFAULT 'created',
    amount_minor bigint NOT NULL CHECK (amount_minor >= 0),
    currency char(3) NOT NULL,
    idempotency_key uuid NOT NULL,
    safe_metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
    authorized_at timestamptz,
    captured_at timestamptz,
    failed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT commerce_payment_attempt_status_valid CHECK (status IN ('created', 'redirected', 'authorized', 'captured', 'failed', 'cancelled', 'refunded')),
    CONSTRAINT commerce_payment_attempt_currency_upper CHECK (currency = upper(currency)),
    CONSTRAINT commerce_payment_attempt_metadata_object CHECK (jsonb_typeof(safe_metadata) = 'object'),
    CONSTRAINT commerce_payment_attempt_idempotency_unique UNIQUE (provider, idempotency_key)
);

CREATE UNIQUE INDEX commerce_payment_attempt_provider_reference_idx
    ON commerce.payment_attempts (provider, provider_reference)
    WHERE provider_reference IS NOT NULL;
CREATE INDEX commerce_payment_attempt_order_idx
    ON commerce.payment_attempts (order_id, created_at DESC, id);

COMMENT ON TABLE commerce.orders IS
    'Immutable server-side price quote. Payment confirmation is a separate webhook-authoritative transition.';
COMMENT ON TABLE commerce.payment_attempts IS
    'Provider interactions without secrets or unfiltered provider payloads. A browser redirect never marks an order paid.';

REVOKE ALL ON commerce.orders, commerce.order_items, commerce.payment_attempts FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS commerce.payment_attempts;
DROP TABLE IF EXISTS commerce.order_items;
DROP TABLE IF EXISTS commerce.orders;
