-- +goose Up
ALTER TABLE learning.meeting_bookings
    ADD COLUMN checkout_expires_at timestamptz;

CREATE INDEX learning_meeting_bookings_checkout_expiry_idx
    ON learning.meeting_bookings(checkout_expires_at,id)
    WHERE status='pending' AND reserved_at IS NULL AND checkout_expires_at IS NOT NULL;

ALTER TABLE commerce.cart_items
    DROP CONSTRAINT commerce_cart_item_quantity_valid,
    DROP CONSTRAINT commerce_cart_item_target_valid,
    DROP CONSTRAINT commerce_cart_item_kind_supported,
    ADD COLUMN meeting_booking_id uuid REFERENCES learning.meeting_bookings(id) ON DELETE RESTRICT;

ALTER TABLE commerce.cart_items
    ADD CONSTRAINT commerce_cart_item_kind_supported CHECK(item_kind IN ('course','product','bundle','event_ticket','meeting_package','meeting_booking')),
    ADD CONSTRAINT commerce_cart_item_target_valid CHECK(
        (item_kind='course' AND course_id IS NOT NULL AND product_id IS NULL AND bundle_id IS NULL AND event_ticket_id IS NULL AND meeting_package_id IS NULL AND meeting_booking_id IS NULL)
        OR (item_kind='product' AND product_id IS NOT NULL AND course_id IS NULL AND bundle_id IS NULL AND event_ticket_id IS NULL AND meeting_package_id IS NULL AND meeting_booking_id IS NULL)
        OR (item_kind='bundle' AND bundle_id IS NOT NULL AND course_id IS NULL AND product_id IS NULL AND event_ticket_id IS NULL AND meeting_package_id IS NULL AND meeting_booking_id IS NULL)
        OR (item_kind='event_ticket' AND event_ticket_id IS NOT NULL AND course_id IS NULL AND product_id IS NULL AND bundle_id IS NULL AND meeting_package_id IS NULL AND meeting_booking_id IS NULL)
        OR (item_kind='meeting_package' AND meeting_package_id IS NOT NULL AND course_id IS NULL AND product_id IS NULL AND bundle_id IS NULL AND event_ticket_id IS NULL AND meeting_booking_id IS NULL)
        OR (item_kind='meeting_booking' AND meeting_booking_id IS NOT NULL AND course_id IS NULL AND product_id IS NULL AND bundle_id IS NULL AND event_ticket_id IS NULL AND meeting_package_id IS NULL)
    ),
    ADD CONSTRAINT commerce_cart_item_quantity_valid CHECK(
        (item_kind IN ('course','bundle','meeting_package','meeting_booking') AND quantity=1)
        OR (item_kind IN ('product','event_ticket') AND quantity BETWEEN 1 AND 99)
    );

CREATE UNIQUE INDEX commerce_cart_meeting_booking_unique_idx
    ON commerce.cart_items(account_id,meeting_booking_id) WHERE item_kind='meeting_booking';
CREATE INDEX commerce_cart_items_meeting_booking_idx
    ON commerce.cart_items(meeting_booking_id,account_id) WHERE item_kind='meeting_booking';

ALTER TABLE commerce.order_items
    DROP CONSTRAINT commerce_order_item_quantity_valid,
    DROP CONSTRAINT commerce_order_item_target_valid,
    DROP CONSTRAINT commerce_order_item_kind_supported,
    ADD COLUMN meeting_booking_id uuid REFERENCES learning.meeting_bookings(id) ON DELETE RESTRICT;

ALTER TABLE commerce.order_items
    ADD CONSTRAINT commerce_order_item_kind_supported CHECK(item_kind IN ('course','product','bundle','event_ticket','meeting_package','meeting_booking')),
    ADD CONSTRAINT commerce_order_item_target_valid CHECK(
        (item_kind='course' AND course_id IS NOT NULL AND product_id IS NULL AND bundle_id IS NULL AND event_ticket_id IS NULL AND meeting_package_id IS NULL AND meeting_booking_id IS NULL AND product_type_snapshot IS NULL)
        OR (item_kind='product' AND product_id IS NOT NULL AND course_id IS NULL AND bundle_id IS NULL AND event_ticket_id IS NULL AND meeting_package_id IS NULL AND meeting_booking_id IS NULL AND product_type_snapshot IN ('virtual','physical'))
        OR (item_kind='bundle' AND bundle_id IS NOT NULL AND course_id IS NULL AND product_id IS NULL AND event_ticket_id IS NULL AND meeting_package_id IS NULL AND meeting_booking_id IS NULL AND product_type_snapshot IS NULL)
        OR (item_kind='event_ticket' AND event_ticket_id IS NOT NULL AND course_id IS NULL AND product_id IS NULL AND bundle_id IS NULL AND meeting_package_id IS NULL AND meeting_booking_id IS NULL AND product_type_snapshot IS NULL)
        OR (item_kind='meeting_package' AND meeting_package_id IS NOT NULL AND course_id IS NULL AND product_id IS NULL AND bundle_id IS NULL AND event_ticket_id IS NULL AND meeting_booking_id IS NULL AND product_type_snapshot IS NULL)
        OR (item_kind='meeting_booking' AND meeting_booking_id IS NOT NULL AND course_id IS NULL AND product_id IS NULL AND bundle_id IS NULL AND event_ticket_id IS NULL AND meeting_package_id IS NULL AND product_type_snapshot IS NULL)
    ),
    ADD CONSTRAINT commerce_order_item_quantity_valid CHECK(
        (item_kind IN ('course','bundle','meeting_package','meeting_booking') AND quantity=1)
        OR (item_kind IN ('product','event_ticket') AND quantity BETWEEN 1 AND 99)
    );

CREATE UNIQUE INDEX commerce_order_meeting_booking_unique_idx
    ON commerce.order_items(order_id,meeting_booking_id) WHERE item_kind='meeting_booking';
CREATE INDEX commerce_order_items_meeting_booking_idx
    ON commerce.order_items(meeting_booking_id,order_id) WHERE item_kind='meeting_booking';

ALTER TABLE commerce.sales
    DROP CONSTRAINT commerce_sale_target_valid,
    DROP CONSTRAINT commerce_sale_item_kind_valid,
    ADD COLUMN meeting_booking_id uuid REFERENCES learning.meeting_bookings(id) ON DELETE RESTRICT;

ALTER TABLE commerce.sales
    ADD CONSTRAINT commerce_sale_item_kind_valid CHECK(item_kind IN ('course','product','bundle','event_ticket','meeting_package','meeting_booking')),
    ADD CONSTRAINT commerce_sale_target_valid CHECK(
        (item_kind='course' AND course_id IS NOT NULL AND product_id IS NULL AND bundle_id IS NULL AND event_ticket_id IS NULL AND meeting_package_id IS NULL AND meeting_booking_id IS NULL AND product_type_snapshot IS NULL)
        OR (item_kind='product' AND product_id IS NOT NULL AND course_id IS NULL AND bundle_id IS NULL AND event_ticket_id IS NULL AND meeting_package_id IS NULL AND meeting_booking_id IS NULL AND product_type_snapshot IN ('virtual','physical'))
        OR (item_kind='bundle' AND bundle_id IS NOT NULL AND course_id IS NULL AND product_id IS NULL AND event_ticket_id IS NULL AND meeting_package_id IS NULL AND meeting_booking_id IS NULL AND product_type_snapshot IS NULL)
        OR (item_kind='event_ticket' AND event_ticket_id IS NOT NULL AND course_id IS NULL AND product_id IS NULL AND bundle_id IS NULL AND meeting_package_id IS NULL AND meeting_booking_id IS NULL AND product_type_snapshot IS NULL)
        OR (item_kind='meeting_package' AND meeting_package_id IS NOT NULL AND course_id IS NULL AND product_id IS NULL AND bundle_id IS NULL AND event_ticket_id IS NULL AND meeting_booking_id IS NULL AND product_type_snapshot IS NULL)
        OR (item_kind='meeting_booking' AND meeting_booking_id IS NOT NULL AND course_id IS NULL AND product_id IS NULL AND bundle_id IS NULL AND event_ticket_id IS NULL AND meeting_package_id IS NULL AND product_type_snapshot IS NULL)
    );

CREATE INDEX commerce_sales_meeting_booking_sold_idx
    ON commerce.sales(meeting_booking_id,sold_at DESC,id DESC) WHERE meeting_booking_id IS NOT NULL;
CREATE UNIQUE INDEX learning_meeting_bookings_commerce_sale_unique_idx
    ON learning.meeting_bookings(sale_id) WHERE sale_id IS NOT NULL;

ALTER TABLE commerce.tax_rules DROP CONSTRAINT commerce_tax_rule_class_valid;
ALTER TABLE commerce.tax_rules
    ADD CONSTRAINT commerce_tax_rule_class_valid CHECK(tax_class IN ('course','bundle','event_ticket','meeting_package','meeting_booking','digital_product','physical_product'));

COMMENT ON COLUMN learning.meeting_bookings.checkout_expires_at IS
    'Expiry of the temporary checkout hold. Paid bookings become durable only after the commerce sale is posted.';

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS(SELECT 1 FROM commerce.cart_items WHERE item_kind='meeting_booking')
       OR EXISTS(SELECT 1 FROM commerce.order_items WHERE item_kind='meeting_booking')
       OR EXISTS(SELECT 1 FROM commerce.sales WHERE item_kind='meeting_booking')
       OR EXISTS(SELECT 1 FROM commerce.tax_rules WHERE tax_class='meeting_booking')
       OR EXISTS(SELECT 1 FROM learning.meeting_bookings WHERE sale_id IS NOT NULL) THEN
        RAISE EXCEPTION 'cannot rollback meeting booking commerce migration while native commerce data exists';
    END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE commerce.tax_rules DROP CONSTRAINT commerce_tax_rule_class_valid;
ALTER TABLE commerce.tax_rules
    ADD CONSTRAINT commerce_tax_rule_class_valid CHECK(tax_class IN ('course','bundle','event_ticket','meeting_package','digital_product','physical_product'));

DROP INDEX learning.learning_meeting_bookings_commerce_sale_unique_idx;
DROP INDEX commerce.commerce_sales_meeting_booking_sold_idx;
ALTER TABLE commerce.sales
    DROP CONSTRAINT commerce_sale_target_valid,
    DROP CONSTRAINT commerce_sale_item_kind_valid,
    DROP COLUMN meeting_booking_id,
    ADD CONSTRAINT commerce_sale_item_kind_valid CHECK(item_kind IN ('course','product','bundle','event_ticket','meeting_package')),
    ADD CONSTRAINT commerce_sale_target_valid CHECK(
        (item_kind='course' AND course_id IS NOT NULL AND product_id IS NULL AND bundle_id IS NULL AND event_ticket_id IS NULL AND meeting_package_id IS NULL AND product_type_snapshot IS NULL)
        OR (item_kind='product' AND product_id IS NOT NULL AND course_id IS NULL AND bundle_id IS NULL AND event_ticket_id IS NULL AND meeting_package_id IS NULL AND product_type_snapshot IN ('virtual','physical'))
        OR (item_kind='bundle' AND bundle_id IS NOT NULL AND course_id IS NULL AND product_id IS NULL AND event_ticket_id IS NULL AND meeting_package_id IS NULL AND product_type_snapshot IS NULL)
        OR (item_kind='event_ticket' AND event_ticket_id IS NOT NULL AND course_id IS NULL AND product_id IS NULL AND bundle_id IS NULL AND meeting_package_id IS NULL AND product_type_snapshot IS NULL)
        OR (item_kind='meeting_package' AND meeting_package_id IS NOT NULL AND course_id IS NULL AND product_id IS NULL AND bundle_id IS NULL AND event_ticket_id IS NULL AND product_type_snapshot IS NULL)
    );

DROP INDEX commerce.commerce_order_items_meeting_booking_idx;
DROP INDEX commerce.commerce_order_meeting_booking_unique_idx;
ALTER TABLE commerce.order_items
    DROP CONSTRAINT commerce_order_item_quantity_valid,
    DROP CONSTRAINT commerce_order_item_target_valid,
    DROP CONSTRAINT commerce_order_item_kind_supported,
    DROP COLUMN meeting_booking_id,
    ADD CONSTRAINT commerce_order_item_kind_supported CHECK(item_kind IN ('course','product','bundle','event_ticket','meeting_package')),
    ADD CONSTRAINT commerce_order_item_target_valid CHECK(
        (item_kind='course' AND course_id IS NOT NULL AND product_id IS NULL AND bundle_id IS NULL AND event_ticket_id IS NULL AND meeting_package_id IS NULL AND product_type_snapshot IS NULL)
        OR (item_kind='product' AND product_id IS NOT NULL AND course_id IS NULL AND bundle_id IS NULL AND event_ticket_id IS NULL AND meeting_package_id IS NULL AND product_type_snapshot IN ('virtual','physical'))
        OR (item_kind='bundle' AND bundle_id IS NOT NULL AND course_id IS NULL AND product_id IS NULL AND event_ticket_id IS NULL AND meeting_package_id IS NULL AND product_type_snapshot IS NULL)
        OR (item_kind='event_ticket' AND event_ticket_id IS NOT NULL AND course_id IS NULL AND product_id IS NULL AND bundle_id IS NULL AND meeting_package_id IS NULL AND product_type_snapshot IS NULL)
        OR (item_kind='meeting_package' AND meeting_package_id IS NOT NULL AND course_id IS NULL AND product_id IS NULL AND bundle_id IS NULL AND event_ticket_id IS NULL AND product_type_snapshot IS NULL)
    ),
    ADD CONSTRAINT commerce_order_item_quantity_valid CHECK(
        (item_kind IN ('course','bundle','meeting_package') AND quantity=1)
        OR (item_kind IN ('product','event_ticket') AND quantity BETWEEN 1 AND 99)
    );

DROP INDEX commerce.commerce_cart_items_meeting_booking_idx;
DROP INDEX commerce.commerce_cart_meeting_booking_unique_idx;
ALTER TABLE commerce.cart_items
    DROP CONSTRAINT commerce_cart_item_quantity_valid,
    DROP CONSTRAINT commerce_cart_item_target_valid,
    DROP CONSTRAINT commerce_cart_item_kind_supported,
    DROP COLUMN meeting_booking_id,
    ADD CONSTRAINT commerce_cart_item_kind_supported CHECK(item_kind IN ('course','product','bundle','event_ticket','meeting_package')),
    ADD CONSTRAINT commerce_cart_item_target_valid CHECK(
        (item_kind='course' AND course_id IS NOT NULL AND product_id IS NULL AND bundle_id IS NULL AND event_ticket_id IS NULL AND meeting_package_id IS NULL)
        OR (item_kind='product' AND product_id IS NOT NULL AND course_id IS NULL AND bundle_id IS NULL AND event_ticket_id IS NULL AND meeting_package_id IS NULL)
        OR (item_kind='bundle' AND bundle_id IS NOT NULL AND course_id IS NULL AND product_id IS NULL AND event_ticket_id IS NULL AND meeting_package_id IS NULL)
        OR (item_kind='event_ticket' AND event_ticket_id IS NOT NULL AND course_id IS NULL AND product_id IS NULL AND bundle_id IS NULL AND meeting_package_id IS NULL)
        OR (item_kind='meeting_package' AND meeting_package_id IS NOT NULL AND course_id IS NULL AND product_id IS NULL AND bundle_id IS NULL AND event_ticket_id IS NULL)
    ),
    ADD CONSTRAINT commerce_cart_item_quantity_valid CHECK(
        (item_kind IN ('course','bundle','meeting_package') AND quantity=1)
        OR (item_kind IN ('product','event_ticket') AND quantity BETWEEN 1 AND 99)
    );

DROP INDEX learning.learning_meeting_bookings_checkout_expiry_idx;
ALTER TABLE learning.meeting_bookings DROP COLUMN checkout_expires_at;
