-- +goose Up
CREATE SCHEMA IF NOT EXISTS commerce;

COMMENT ON SCHEMA commerce IS
    'Server-authoritative carts, orders, prices and payment orchestration.';

CREATE TABLE commerce.cart_items (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE CASCADE,
    item_kind text NOT NULL DEFAULT 'course',
    course_id uuid NOT NULL REFERENCES learning.courses(id) ON DELETE CASCADE,
    quantity integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT commerce_cart_item_kind_supported CHECK (item_kind = 'course'),
    CONSTRAINT commerce_course_cart_quantity_one CHECK (quantity = 1),
    CONSTRAINT commerce_course_cart_unique UNIQUE (account_id, course_id)
);

CREATE INDEX commerce_cart_items_account_created_idx
    ON commerce.cart_items (account_id, created_at DESC, id);
CREATE INDEX commerce_cart_items_course_idx
    ON commerce.cart_items (course_id, account_id);

COMMENT ON TABLE commerce.cart_items IS
    'Authenticated cart selections only. Prices are always resolved from the authoritative catalogue and never accepted from a browser.';

REVOKE ALL ON SCHEMA commerce FROM PUBLIC;
REVOKE ALL ON commerce.cart_items FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS commerce.cart_items;
DROP SCHEMA IF EXISTS commerce;
