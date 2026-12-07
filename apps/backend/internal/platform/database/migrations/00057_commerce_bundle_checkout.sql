-- +goose Up
ALTER TABLE commerce.cart_items
    DROP CONSTRAINT commerce_cart_item_quantity_valid,
    DROP CONSTRAINT commerce_cart_item_target_valid,
    DROP CONSTRAINT commerce_cart_item_kind_supported,
    ADD COLUMN bundle_id uuid REFERENCES learning.bundles(id) ON DELETE CASCADE;

ALTER TABLE commerce.cart_items
    ADD CONSTRAINT commerce_cart_item_kind_supported CHECK(item_kind IN ('course','product','bundle')),
    ADD CONSTRAINT commerce_cart_item_target_valid CHECK(
        (item_kind='course' AND course_id IS NOT NULL AND product_id IS NULL AND bundle_id IS NULL)
        OR (item_kind='product' AND product_id IS NOT NULL AND course_id IS NULL AND bundle_id IS NULL)
        OR (item_kind='bundle' AND bundle_id IS NOT NULL AND course_id IS NULL AND product_id IS NULL)
    ),
    ADD CONSTRAINT commerce_cart_item_quantity_valid CHECK(
        (item_kind IN ('course','bundle') AND quantity=1)
        OR (item_kind='product' AND quantity BETWEEN 1 AND 99)
    );

CREATE UNIQUE INDEX commerce_cart_bundle_unique_idx
    ON commerce.cart_items(account_id,bundle_id) WHERE item_kind='bundle';
CREATE INDEX commerce_cart_items_bundle_idx
    ON commerce.cart_items(bundle_id,account_id) WHERE item_kind='bundle';

ALTER TABLE commerce.order_items
    DROP CONSTRAINT commerce_order_item_quantity_valid,
    DROP CONSTRAINT commerce_order_item_target_valid,
    DROP CONSTRAINT commerce_order_item_kind_supported,
    ADD COLUMN bundle_id uuid REFERENCES learning.bundles(id) ON DELETE RESTRICT;

ALTER TABLE commerce.order_items
    ADD CONSTRAINT commerce_order_item_kind_supported CHECK(item_kind IN ('course','product','bundle')),
    ADD CONSTRAINT commerce_order_item_target_valid CHECK(
        (item_kind='course' AND course_id IS NOT NULL AND product_id IS NULL AND bundle_id IS NULL AND product_type_snapshot IS NULL)
        OR (item_kind='product' AND product_id IS NOT NULL AND course_id IS NULL AND bundle_id IS NULL AND product_type_snapshot IN ('virtual','physical'))
        OR (item_kind='bundle' AND bundle_id IS NOT NULL AND course_id IS NULL AND product_id IS NULL AND product_type_snapshot IS NULL)
    ),
    ADD CONSTRAINT commerce_order_item_quantity_valid CHECK(
        (item_kind IN ('course','bundle') AND quantity=1)
        OR (item_kind='product' AND quantity BETWEEN 1 AND 99)
    );

CREATE UNIQUE INDEX commerce_order_bundle_unique_idx
    ON commerce.order_items(order_id,bundle_id) WHERE item_kind='bundle';
CREATE INDEX commerce_order_items_bundle_idx
    ON commerce.order_items(bundle_id,order_id) WHERE item_kind='bundle';

ALTER TABLE commerce.sales
    DROP CONSTRAINT commerce_sale_target_valid,
    DROP CONSTRAINT commerce_sale_item_kind_valid,
    ADD COLUMN bundle_id uuid REFERENCES learning.bundles(id) ON DELETE RESTRICT;

ALTER TABLE commerce.sales
    ADD CONSTRAINT commerce_sale_item_kind_valid CHECK(item_kind IN ('course','product','bundle')),
    ADD CONSTRAINT commerce_sale_target_valid CHECK(
        (item_kind='course' AND course_id IS NOT NULL AND product_id IS NULL AND bundle_id IS NULL AND product_type_snapshot IS NULL)
        OR (item_kind='product' AND product_id IS NOT NULL AND course_id IS NULL AND bundle_id IS NULL AND product_type_snapshot IN ('virtual','physical'))
        OR (item_kind='bundle' AND bundle_id IS NOT NULL AND course_id IS NULL AND product_id IS NULL AND product_type_snapshot IS NULL)
    );

CREATE INDEX commerce_sales_bundle_sold_idx
    ON commerce.sales(bundle_id,sold_at DESC,id DESC) WHERE bundle_id IS NOT NULL;

DROP INDEX learning.learning_enrollments_native_active_idx;
ALTER TABLE learning.enrollments
    ADD COLUMN source_bundle_id uuid REFERENCES learning.bundles(id) ON DELETE RESTRICT,
    ADD COLUMN source_order_item_id uuid REFERENCES commerce.order_items(id) ON DELETE RESTRICT;

ALTER TABLE learning.enrollments
    ADD CONSTRAINT learning_enrollment_bundle_source_valid CHECK(
        (source_kind='bundle' AND (
            (legacy_sale_id IS NOT NULL AND source_bundle_id IS NULL AND source_order_item_id IS NULL)
            OR (source_bundle_id IS NOT NULL AND source_order_item_id IS NOT NULL)
        ))
        OR (source_kind<>'bundle' AND source_bundle_id IS NULL AND source_order_item_id IS NULL)
    );

CREATE UNIQUE INDEX learning_enrollments_native_active_non_bundle_idx
    ON learning.enrollments(account_id,course_id,source_kind)
    WHERE legacy_sale_id IS NULL AND source_kind<>'bundle' AND status IN ('active','completed');
CREATE UNIQUE INDEX learning_enrollments_native_bundle_idx
    ON learning.enrollments(account_id,course_id,source_order_item_id)
    WHERE legacy_sale_id IS NULL AND source_kind='bundle' AND status IN ('active','completed');
CREATE INDEX learning_enrollments_bundle_source_idx
    ON learning.enrollments(source_bundle_id,source_order_item_id,account_id)
    WHERE source_kind='bundle';

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS(SELECT 1 FROM commerce.cart_items WHERE item_kind='bundle')
       OR EXISTS(SELECT 1 FROM commerce.order_items WHERE item_kind='bundle')
       OR EXISTS(SELECT 1 FROM commerce.sales WHERE item_kind='bundle')
       OR EXISTS(SELECT 1 FROM learning.enrollments WHERE source_kind='bundle' AND legacy_sale_id IS NULL) THEN
        RAISE EXCEPTION 'cannot rollback bundle checkout migration while native bundle commerce data exists';
    END IF;
END $$;
-- +goose StatementEnd

DROP INDEX learning.learning_enrollments_bundle_source_idx;
DROP INDEX learning.learning_enrollments_native_bundle_idx;
DROP INDEX learning.learning_enrollments_native_active_non_bundle_idx;
ALTER TABLE learning.enrollments
    DROP CONSTRAINT learning_enrollment_bundle_source_valid,
    DROP COLUMN source_order_item_id,
    DROP COLUMN source_bundle_id;
CREATE UNIQUE INDEX learning_enrollments_native_active_idx
    ON learning.enrollments(account_id,course_id,source_kind)
    WHERE legacy_sale_id IS NULL AND status IN ('active','completed');

DROP INDEX commerce.commerce_sales_bundle_sold_idx;
ALTER TABLE commerce.sales
    DROP CONSTRAINT commerce_sale_target_valid,
    DROP CONSTRAINT commerce_sale_item_kind_valid,
    DROP COLUMN bundle_id,
    ADD CONSTRAINT commerce_sale_item_kind_valid CHECK(item_kind IN ('course','product')),
    ADD CONSTRAINT commerce_sale_target_valid CHECK(
        (item_kind='course' AND course_id IS NOT NULL AND product_id IS NULL AND product_type_snapshot IS NULL)
        OR (item_kind='product' AND course_id IS NULL AND product_id IS NOT NULL AND product_type_snapshot IN ('virtual','physical'))
    );

DROP INDEX commerce.commerce_order_items_bundle_idx;
DROP INDEX commerce.commerce_order_bundle_unique_idx;
ALTER TABLE commerce.order_items
    DROP CONSTRAINT commerce_order_item_quantity_valid,
    DROP CONSTRAINT commerce_order_item_target_valid,
    DROP CONSTRAINT commerce_order_item_kind_supported,
    DROP COLUMN bundle_id,
    ADD CONSTRAINT commerce_order_item_kind_supported CHECK(item_kind IN ('course','product')),
    ADD CONSTRAINT commerce_order_item_target_valid CHECK(
        (item_kind='course' AND course_id IS NOT NULL AND product_id IS NULL AND product_type_snapshot IS NULL)
        OR (item_kind='product' AND product_id IS NOT NULL AND course_id IS NULL AND product_type_snapshot IN ('virtual','physical'))
    ),
    ADD CONSTRAINT commerce_order_item_quantity_valid CHECK(
        (item_kind='course' AND quantity=1)
        OR (item_kind='product' AND quantity BETWEEN 1 AND 99)
    );

DROP INDEX commerce.commerce_cart_items_bundle_idx;
DROP INDEX commerce.commerce_cart_bundle_unique_idx;
ALTER TABLE commerce.cart_items
    DROP CONSTRAINT commerce_cart_item_quantity_valid,
    DROP CONSTRAINT commerce_cart_item_target_valid,
    DROP CONSTRAINT commerce_cart_item_kind_supported,
    DROP COLUMN bundle_id,
    ADD CONSTRAINT commerce_cart_item_kind_supported CHECK(item_kind IN ('course','product')),
    ADD CONSTRAINT commerce_cart_item_target_valid CHECK(
        (item_kind='course' AND course_id IS NOT NULL AND product_id IS NULL)
        OR (item_kind='product' AND product_id IS NOT NULL AND course_id IS NULL)
    ),
    ADD CONSTRAINT commerce_cart_item_quantity_valid CHECK(
        (item_kind='course' AND quantity=1)
        OR (item_kind='product' AND quantity BETWEEN 1 AND 99)
    );
