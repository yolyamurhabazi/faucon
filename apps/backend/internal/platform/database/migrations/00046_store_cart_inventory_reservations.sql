-- +goose Up
ALTER TABLE commerce.cart_items
    DROP CONSTRAINT commerce_cart_item_kind_supported,
    DROP CONSTRAINT commerce_course_cart_quantity_one,
    DROP CONSTRAINT commerce_course_cart_unique,
    ALTER COLUMN course_id DROP NOT NULL,
    ADD COLUMN product_id uuid REFERENCES commerce.products(id) ON DELETE CASCADE;

ALTER TABLE commerce.cart_items
    ADD CONSTRAINT commerce_cart_item_kind_supported
        CHECK (item_kind IN ('course','product')),
    ADD CONSTRAINT commerce_cart_item_target_valid
        CHECK (
            (item_kind='course' AND course_id IS NOT NULL AND product_id IS NULL)
            OR (item_kind='product' AND product_id IS NOT NULL AND course_id IS NULL)
        ),
    ADD CONSTRAINT commerce_cart_item_quantity_valid
        CHECK (
            (item_kind='course' AND quantity=1)
            OR (item_kind='product' AND quantity BETWEEN 1 AND 99)
        );

CREATE UNIQUE INDEX commerce_cart_course_unique_idx
    ON commerce.cart_items(account_id,course_id)
    WHERE item_kind='course';
CREATE UNIQUE INDEX commerce_cart_product_unique_idx
    ON commerce.cart_items(account_id,product_id)
    WHERE item_kind='product';
CREATE INDEX commerce_cart_items_product_idx
    ON commerce.cart_items(product_id,account_id)
    WHERE item_kind='product';

ALTER TABLE commerce.orders
    DROP CONSTRAINT commerce_order_totals_consistent,
    ADD COLUMN shipping_minor bigint NOT NULL DEFAULT 0 CHECK(shipping_minor>=0);

ALTER TABLE commerce.orders
    ADD CONSTRAINT commerce_order_totals_consistent
        CHECK (
            discount_minor<=subtotal_minor
            AND total_minor=subtotal_minor-discount_minor+tax_minor+shipping_minor
        );

ALTER TABLE commerce.order_items
    DROP CONSTRAINT commerce_order_item_kind_supported,
    DROP CONSTRAINT commerce_order_course_quantity_one,
    DROP CONSTRAINT commerce_order_item_totals_consistent,
    DROP CONSTRAINT commerce_order_course_unique,
    ALTER COLUMN course_id DROP NOT NULL,
    ADD COLUMN product_id uuid REFERENCES commerce.products(id) ON DELETE RESTRICT,
    ADD COLUMN product_type_snapshot text,
    ADD COLUMN shipping_minor bigint NOT NULL DEFAULT 0 CHECK(shipping_minor>=0);

ALTER TABLE commerce.order_items
    ADD CONSTRAINT commerce_order_item_kind_supported
        CHECK(item_kind IN ('course','product')),
    ADD CONSTRAINT commerce_order_item_target_valid
        CHECK(
            (item_kind='course' AND course_id IS NOT NULL AND product_id IS NULL AND product_type_snapshot IS NULL)
            OR (item_kind='product' AND product_id IS NOT NULL AND course_id IS NULL AND product_type_snapshot IN ('virtual','physical'))
        ),
    ADD CONSTRAINT commerce_order_item_quantity_valid
        CHECK(
            (item_kind='course' AND quantity=1)
            OR (item_kind='product' AND quantity BETWEEN 1 AND 99)
        ),
    ADD CONSTRAINT commerce_order_item_totals_consistent
        CHECK(
            subtotal_minor=unit_price_minor*quantity
            AND discount_minor<=subtotal_minor
            AND total_minor=subtotal_minor-discount_minor+tax_minor+shipping_minor
        );

CREATE UNIQUE INDEX commerce_order_course_unique_idx
    ON commerce.order_items(order_id,course_id)
    WHERE item_kind='course';
CREATE UNIQUE INDEX commerce_order_product_unique_idx
    ON commerce.order_items(order_id,product_id)
    WHERE item_kind='product';
CREATE INDEX commerce_order_items_product_idx
    ON commerce.order_items(product_id,order_id);

CREATE TABLE commerce.inventory_reservations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    order_item_id uuid NOT NULL UNIQUE REFERENCES commerce.order_items(id) ON DELETE RESTRICT,
    product_id uuid NOT NULL REFERENCES commerce.products(id) ON DELETE RESTRICT,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    quantity integer NOT NULL CHECK(quantity BETWEEN 1 AND 99),
    status text NOT NULL DEFAULT 'active' CHECK(status IN ('active','consumed','released','expired')),
    expires_at timestamptz NOT NULL,
    consumed_at timestamptz,
    released_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT commerce_inventory_reservation_lifecycle_valid CHECK(
        (status='active' AND consumed_at IS NULL AND released_at IS NULL)
        OR (status='consumed' AND consumed_at IS NOT NULL AND released_at IS NULL)
        OR (status IN ('released','expired') AND consumed_at IS NULL AND released_at IS NOT NULL)
    )
);

CREATE INDEX commerce_inventory_reservations_product_active_idx
    ON commerce.inventory_reservations(product_id,expires_at,id)
    WHERE status='active';
CREATE INDEX commerce_inventory_reservations_account_idx
    ON commerce.inventory_reservations(account_id,created_at DESC,id);

COMMENT ON TABLE commerce.inventory_reservations IS
    'Short-lived, server-authoritative product stock reservations created with an immutable order quote. Cart presence alone never reserves inventory.';

REVOKE ALL ON commerce.inventory_reservations FROM PUBLIC;

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS(SELECT 1 FROM commerce.cart_items WHERE item_kind='product')
       OR EXISTS(SELECT 1 FROM commerce.order_items WHERE item_kind='product')
       OR EXISTS(SELECT 1 FROM commerce.inventory_reservations) THEN
        RAISE EXCEPTION 'cannot rollback product cart migration while product commerce data exists';
    END IF;
END $$;
-- +goose StatementEnd

DROP TABLE commerce.inventory_reservations;

DROP INDEX commerce.commerce_order_items_product_idx;
DROP INDEX commerce.commerce_order_product_unique_idx;
DROP INDEX commerce.commerce_order_course_unique_idx;

ALTER TABLE commerce.order_items
    DROP CONSTRAINT commerce_order_item_totals_consistent,
    DROP CONSTRAINT commerce_order_item_quantity_valid,
    DROP CONSTRAINT commerce_order_item_target_valid,
    DROP CONSTRAINT commerce_order_item_kind_supported,
    DROP COLUMN shipping_minor,
    DROP COLUMN product_type_snapshot,
    DROP COLUMN product_id,
    ALTER COLUMN course_id SET NOT NULL,
    ADD CONSTRAINT commerce_order_item_kind_supported CHECK(item_kind='course'),
    ADD CONSTRAINT commerce_order_course_quantity_one CHECK(quantity=1),
    ADD CONSTRAINT commerce_order_item_totals_consistent CHECK(
        subtotal_minor=unit_price_minor*quantity
        AND discount_minor<=subtotal_minor
        AND total_minor=subtotal_minor-discount_minor+tax_minor
    ),
    ADD CONSTRAINT commerce_order_course_unique UNIQUE(order_id,course_id);

ALTER TABLE commerce.orders
    DROP CONSTRAINT commerce_order_totals_consistent,
    DROP COLUMN shipping_minor,
    ADD CONSTRAINT commerce_order_totals_consistent CHECK(
        discount_minor<=subtotal_minor
        AND total_minor=subtotal_minor-discount_minor+tax_minor
    );

DROP INDEX commerce.commerce_cart_items_product_idx;
DROP INDEX commerce.commerce_cart_product_unique_idx;
DROP INDEX commerce.commerce_cart_course_unique_idx;

ALTER TABLE commerce.cart_items
    DROP CONSTRAINT commerce_cart_item_quantity_valid,
    DROP CONSTRAINT commerce_cart_item_target_valid,
    DROP CONSTRAINT commerce_cart_item_kind_supported,
    DROP COLUMN product_id,
    ALTER COLUMN course_id SET NOT NULL,
    ADD CONSTRAINT commerce_cart_item_kind_supported CHECK(item_kind='course'),
    ADD CONSTRAINT commerce_course_cart_quantity_one CHECK(quantity=1),
    ADD CONSTRAINT commerce_course_cart_unique UNIQUE(account_id,course_id);
