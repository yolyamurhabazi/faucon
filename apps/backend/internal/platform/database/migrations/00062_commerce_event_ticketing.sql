-- +goose Up
ALTER TABLE commerce.cart_items
    DROP CONSTRAINT commerce_cart_item_quantity_valid,
    DROP CONSTRAINT commerce_cart_item_target_valid,
    DROP CONSTRAINT commerce_cart_item_kind_supported,
    ADD COLUMN event_ticket_id uuid REFERENCES community.event_tickets(id) ON DELETE CASCADE;

ALTER TABLE commerce.cart_items
    ADD CONSTRAINT commerce_cart_item_kind_supported CHECK(item_kind IN ('course','product','bundle','event_ticket')),
    ADD CONSTRAINT commerce_cart_item_target_valid CHECK(
        (item_kind='course' AND course_id IS NOT NULL AND product_id IS NULL AND bundle_id IS NULL AND event_ticket_id IS NULL)
        OR (item_kind='product' AND product_id IS NOT NULL AND course_id IS NULL AND bundle_id IS NULL AND event_ticket_id IS NULL)
        OR (item_kind='bundle' AND bundle_id IS NOT NULL AND course_id IS NULL AND product_id IS NULL AND event_ticket_id IS NULL)
        OR (item_kind='event_ticket' AND event_ticket_id IS NOT NULL AND course_id IS NULL AND product_id IS NULL AND bundle_id IS NULL)
    ),
    ADD CONSTRAINT commerce_cart_item_quantity_valid CHECK(
        (item_kind IN ('course','bundle') AND quantity=1)
        OR (item_kind IN ('product','event_ticket') AND quantity BETWEEN 1 AND 99)
    );

CREATE UNIQUE INDEX commerce_cart_event_ticket_unique_idx
    ON commerce.cart_items(account_id,event_ticket_id) WHERE item_kind='event_ticket';
CREATE INDEX commerce_cart_items_event_ticket_idx
    ON commerce.cart_items(event_ticket_id,account_id) WHERE item_kind='event_ticket';

ALTER TABLE commerce.order_items
    DROP CONSTRAINT commerce_order_item_quantity_valid,
    DROP CONSTRAINT commerce_order_item_target_valid,
    DROP CONSTRAINT commerce_order_item_kind_supported,
    ADD COLUMN event_ticket_id uuid REFERENCES community.event_tickets(id) ON DELETE RESTRICT;

ALTER TABLE commerce.order_items
    ADD CONSTRAINT commerce_order_item_kind_supported CHECK(item_kind IN ('course','product','bundle','event_ticket')),
    ADD CONSTRAINT commerce_order_item_target_valid CHECK(
        (item_kind='course' AND course_id IS NOT NULL AND product_id IS NULL AND bundle_id IS NULL AND event_ticket_id IS NULL AND product_type_snapshot IS NULL)
        OR (item_kind='product' AND product_id IS NOT NULL AND course_id IS NULL AND bundle_id IS NULL AND event_ticket_id IS NULL AND product_type_snapshot IN ('virtual','physical'))
        OR (item_kind='bundle' AND bundle_id IS NOT NULL AND course_id IS NULL AND product_id IS NULL AND event_ticket_id IS NULL AND product_type_snapshot IS NULL)
        OR (item_kind='event_ticket' AND event_ticket_id IS NOT NULL AND course_id IS NULL AND product_id IS NULL AND bundle_id IS NULL AND product_type_snapshot IS NULL)
    ),
    ADD CONSTRAINT commerce_order_item_quantity_valid CHECK(
        (item_kind IN ('course','bundle') AND quantity=1)
        OR (item_kind IN ('product','event_ticket') AND quantity BETWEEN 1 AND 99)
    );

CREATE UNIQUE INDEX commerce_order_event_ticket_unique_idx
    ON commerce.order_items(order_id,event_ticket_id) WHERE item_kind='event_ticket';
CREATE INDEX commerce_order_items_event_ticket_idx
    ON commerce.order_items(event_ticket_id,order_id) WHERE item_kind='event_ticket';

ALTER TABLE commerce.sales
    DROP CONSTRAINT commerce_sale_target_valid,
    DROP CONSTRAINT commerce_sale_item_kind_valid,
    ADD COLUMN event_ticket_id uuid REFERENCES community.event_tickets(id) ON DELETE RESTRICT;

ALTER TABLE commerce.sales
    ADD CONSTRAINT commerce_sale_item_kind_valid CHECK(item_kind IN ('course','product','bundle','event_ticket')),
    ADD CONSTRAINT commerce_sale_target_valid CHECK(
        (item_kind='course' AND course_id IS NOT NULL AND product_id IS NULL AND bundle_id IS NULL AND event_ticket_id IS NULL AND product_type_snapshot IS NULL)
        OR (item_kind='product' AND product_id IS NOT NULL AND course_id IS NULL AND bundle_id IS NULL AND event_ticket_id IS NULL AND product_type_snapshot IN ('virtual','physical'))
        OR (item_kind='bundle' AND bundle_id IS NOT NULL AND course_id IS NULL AND product_id IS NULL AND event_ticket_id IS NULL AND product_type_snapshot IS NULL)
        OR (item_kind='event_ticket' AND event_ticket_id IS NOT NULL AND course_id IS NULL AND product_id IS NULL AND bundle_id IS NULL AND product_type_snapshot IS NULL)
    );

CREATE INDEX commerce_sales_event_ticket_sold_idx
    ON commerce.sales(event_ticket_id,sold_at DESC,id DESC) WHERE event_ticket_id IS NOT NULL;

CREATE TABLE commerce.event_ticket_reservations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    order_item_id uuid NOT NULL UNIQUE REFERENCES commerce.order_items(id) ON DELETE RESTRICT,
    ticket_id uuid NOT NULL REFERENCES community.event_tickets(id) ON DELETE RESTRICT,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    quantity integer NOT NULL CHECK(quantity BETWEEN 1 AND 99),
    status varchar(16) NOT NULL DEFAULT 'active' CHECK(status IN ('active','held','consumed','released','expired')),
    expires_at timestamptz,
    held_at timestamptz,
    consumed_at timestamptz,
    released_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT commerce_event_ticket_reservation_expiry_valid CHECK(
        (status='active' AND expires_at IS NOT NULL)
        OR (status<>'active')
    )
);

CREATE INDEX commerce_event_ticket_reservations_capacity_idx
    ON commerce.event_ticket_reservations(ticket_id,status,expires_at,id);
CREATE INDEX commerce_event_ticket_reservations_account_idx
    ON commerce.event_ticket_reservations(account_id,status,created_at DESC,id DESC);

ALTER TABLE community.event_ticket_sales
    ADD COLUMN sale_id uuid REFERENCES commerce.sales(id) ON DELETE RESTRICT,
    ADD COLUMN order_item_id uuid REFERENCES commerce.order_items(id) ON DELETE RESTRICT,
    ADD COLUMN ticket_sequence integer CHECK(ticket_sequence IS NULL OR ticket_sequence>0),
    ADD COLUMN status varchar(16) NOT NULL DEFAULT 'active' CHECK(status IN ('active','refunded','cancelled')),
    ADD COLUMN refunded_at timestamptz;

ALTER TABLE community.event_ticket_sales
    ADD CONSTRAINT community_event_ticket_sale_refund_valid CHECK(
        (status='refunded' AND refunded_at IS NOT NULL)
        OR (status<>'refunded' AND refunded_at IS NULL)
    );

CREATE UNIQUE INDEX community_event_ticket_sales_order_sequence_idx
    ON community.event_ticket_sales(order_item_id,ticket_sequence)
    WHERE order_item_id IS NOT NULL AND ticket_sequence IS NOT NULL;
CREATE INDEX community_event_ticket_sales_sale_idx
    ON community.event_ticket_sales(sale_id,id) WHERE sale_id IS NOT NULL;

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS(SELECT 1 FROM commerce.cart_items WHERE item_kind='event_ticket')
       OR EXISTS(SELECT 1 FROM commerce.order_items WHERE item_kind='event_ticket')
       OR EXISTS(SELECT 1 FROM commerce.sales WHERE item_kind='event_ticket')
       OR EXISTS(SELECT 1 FROM commerce.event_ticket_reservations)
       OR EXISTS(SELECT 1 FROM community.event_ticket_sales WHERE order_item_id IS NOT NULL OR sale_id IS NOT NULL) THEN
        RAISE EXCEPTION 'cannot rollback event ticket commerce migration while native ticket commerce data exists';
    END IF;
END $$;
-- +goose StatementEnd

DROP INDEX community.community_event_ticket_sales_sale_idx;
DROP INDEX community.community_event_ticket_sales_order_sequence_idx;
ALTER TABLE community.event_ticket_sales
    DROP CONSTRAINT community_event_ticket_sale_refund_valid,
    DROP COLUMN refunded_at,
    DROP COLUMN status,
    DROP COLUMN ticket_sequence,
    DROP COLUMN order_item_id,
    DROP COLUMN sale_id;

DROP TABLE commerce.event_ticket_reservations;

DROP INDEX commerce.commerce_sales_event_ticket_sold_idx;
ALTER TABLE commerce.sales
    DROP CONSTRAINT commerce_sale_target_valid,
    DROP CONSTRAINT commerce_sale_item_kind_valid,
    DROP COLUMN event_ticket_id,
    ADD CONSTRAINT commerce_sale_item_kind_valid CHECK(item_kind IN ('course','product','bundle')),
    ADD CONSTRAINT commerce_sale_target_valid CHECK(
        (item_kind='course' AND course_id IS NOT NULL AND product_id IS NULL AND bundle_id IS NULL AND product_type_snapshot IS NULL)
        OR (item_kind='product' AND product_id IS NOT NULL AND course_id IS NULL AND bundle_id IS NULL AND product_type_snapshot IN ('virtual','physical'))
        OR (item_kind='bundle' AND bundle_id IS NOT NULL AND course_id IS NULL AND product_id IS NULL AND product_type_snapshot IS NULL)
    );

DROP INDEX commerce.commerce_order_items_event_ticket_idx;
DROP INDEX commerce.commerce_order_event_ticket_unique_idx;
ALTER TABLE commerce.order_items
    DROP CONSTRAINT commerce_order_item_quantity_valid,
    DROP CONSTRAINT commerce_order_item_target_valid,
    DROP CONSTRAINT commerce_order_item_kind_supported,
    DROP COLUMN event_ticket_id,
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

DROP INDEX commerce.commerce_cart_items_event_ticket_idx;
DROP INDEX commerce.commerce_cart_event_ticket_unique_idx;
ALTER TABLE commerce.cart_items
    DROP CONSTRAINT commerce_cart_item_quantity_valid,
    DROP CONSTRAINT commerce_cart_item_target_valid,
    DROP CONSTRAINT commerce_cart_item_kind_supported,
    DROP COLUMN event_ticket_id,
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
