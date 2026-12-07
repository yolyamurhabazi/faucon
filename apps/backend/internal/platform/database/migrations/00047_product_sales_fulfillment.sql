-- +goose Up
ALTER TABLE commerce.order_items
    ADD COLUMN commission_basis_points_snapshot integer NOT NULL DEFAULT 0
        CHECK(commission_basis_points_snapshot BETWEEN 0 AND 10000);

ALTER TABLE commerce.sales
    DROP CONSTRAINT commerce_sale_item_kind_valid,
    DROP CONSTRAINT commerce_sale_totals_consistent,
    ADD COLUMN product_id uuid REFERENCES commerce.products(id) ON DELETE RESTRICT,
    ADD COLUMN product_type_snapshot text,
    ADD COLUMN shipping_minor bigint NOT NULL DEFAULT 0 CHECK(shipping_minor>=0);

ALTER TABLE commerce.sales
    ADD CONSTRAINT commerce_sale_item_kind_valid CHECK(item_kind IN ('course','product')),
    ADD CONSTRAINT commerce_sale_target_valid CHECK(
        (item_kind='course' AND course_id IS NOT NULL AND product_id IS NULL AND product_type_snapshot IS NULL)
        OR
        (item_kind='product' AND course_id IS NULL AND product_id IS NOT NULL AND product_type_snapshot IN ('virtual','physical'))
    ),
    ADD CONSTRAINT commerce_sale_totals_consistent CHECK(
        discount_minor<=amount_minor
        AND total_minor=amount_minor-discount_minor+tax_minor+shipping_minor
        AND commission_minor<=amount_minor-discount_minor
        AND seller_net_minor=total_minor-tax_minor-commission_minor
    );

CREATE INDEX commerce_sales_product_sold_idx
    ON commerce.sales(product_id,sold_at DESC,id DESC)
    WHERE product_id IS NOT NULL;

ALTER TABLE commerce.product_entitlements
    ADD COLUMN order_item_id uuid REFERENCES commerce.order_items(id) ON DELETE RESTRICT,
    ADD COLUMN revoked_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL;

CREATE UNIQUE INDEX commerce_product_entitlements_order_item_unique_idx
    ON commerce.product_entitlements(order_item_id)
    WHERE order_item_id IS NOT NULL;

DROP INDEX commerce.commerce_inventory_reservations_product_active_idx;
ALTER TABLE commerce.inventory_reservations
    DROP CONSTRAINT inventory_reservations_status_check,
    DROP CONSTRAINT commerce_inventory_reservation_lifecycle_valid,
    ALTER COLUMN expires_at DROP NOT NULL;

ALTER TABLE commerce.inventory_reservations
    ADD CONSTRAINT inventory_reservations_status_check
        CHECK(status IN ('active','held','consumed','released','expired')),
    ADD CONSTRAINT commerce_inventory_reservation_lifecycle_valid CHECK(
        (status='active' AND expires_at IS NOT NULL AND consumed_at IS NULL AND released_at IS NULL)
        OR (status='held' AND expires_at IS NULL AND consumed_at IS NULL AND released_at IS NULL)
        OR (status='consumed' AND consumed_at IS NOT NULL AND released_at IS NULL)
        OR (status IN ('released','expired') AND consumed_at IS NULL AND released_at IS NOT NULL)
    );

CREATE INDEX commerce_inventory_reservations_product_committed_idx
    ON commerce.inventory_reservations(product_id,status,expires_at,id)
    WHERE status IN ('active','held');

CREATE TABLE commerce.order_shipping_addresses (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id uuid NOT NULL UNIQUE REFERENCES commerce.orders(id) ON DELETE RESTRICT,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    encrypted_payload bytea NOT NULL,
    payload_sha256 char(64) NOT NULL,
    key_version smallint NOT NULL DEFAULT 1 CHECK(key_version>0),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT commerce_order_shipping_payload_valid CHECK(octet_length(encrypted_payload)>28),
    CONSTRAINT commerce_order_shipping_digest_valid CHECK(payload_sha256~'^[0-9a-f]{64}$')
);

CREATE INDEX commerce_order_shipping_addresses_account_idx
    ON commerce.order_shipping_addresses(account_id,created_at DESC,id);

CREATE TABLE commerce.order_fulfillments (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    order_item_id uuid NOT NULL UNIQUE REFERENCES commerce.order_items(id) ON DELETE RESTRICT,
    product_id uuid NOT NULL REFERENCES commerce.products(id) ON DELETE RESTRICT,
    buyer_account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    seller_account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    fulfillment_kind text NOT NULL CHECK(fulfillment_kind IN ('virtual','physical')),
    status text NOT NULL CHECK(status IN ('available','pending','processing','shipped','delivered','refunded','cancelled')),
    quantity integer NOT NULL CHECK(quantity BETWEEN 1 AND 99),
    restocked boolean NOT NULL DEFAULT false,
    available_at timestamptz,
    shipped_at timestamptz,
    delivered_at timestamptz,
    refunded_at timestamptz,
    cancelled_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT commerce_order_fulfillment_state_valid CHECK(
        (fulfillment_kind='virtual' AND status='available' AND available_at IS NOT NULL AND shipped_at IS NULL AND delivered_at IS NULL)
        OR (fulfillment_kind='virtual' AND status IN ('refunded','cancelled') AND available_at IS NOT NULL)
        OR (fulfillment_kind='physical' AND status IN ('pending','processing') AND shipped_at IS NULL AND delivered_at IS NULL)
        OR (fulfillment_kind='physical' AND status='shipped' AND shipped_at IS NOT NULL AND delivered_at IS NULL)
        OR (fulfillment_kind='physical' AND status='delivered' AND shipped_at IS NOT NULL AND delivered_at IS NOT NULL)
        OR (fulfillment_kind='physical' AND status IN ('refunded','cancelled'))
    ),
    CONSTRAINT commerce_order_fulfillment_refund_valid CHECK(
        (status='refunded' AND refunded_at IS NOT NULL) OR (status<>'refunded' AND refunded_at IS NULL)
    ),
    CONSTRAINT commerce_order_fulfillment_cancel_valid CHECK(
        (status='cancelled' AND cancelled_at IS NOT NULL) OR (status<>'cancelled' AND cancelled_at IS NULL)
    )
);

CREATE INDEX commerce_order_fulfillments_buyer_idx
    ON commerce.order_fulfillments(buyer_account_id,status,created_at DESC,id);
CREATE INDEX commerce_order_fulfillments_seller_idx
    ON commerce.order_fulfillments(seller_account_id,status,created_at DESC,id);
CREATE INDEX commerce_order_fulfillments_product_idx
    ON commerce.order_fulfillments(product_id,status,created_at DESC,id);

COMMENT ON TABLE commerce.order_shipping_addresses IS
    'Encrypted, order-scoped delivery snapshots. Plain addresses are never stored in PostgreSQL or emitted in audit/outbox payloads.';
COMMENT ON TABLE commerce.order_fulfillments IS
    'Authoritative product delivery projection created atomically with the financial sale.';
COMMENT ON COLUMN commerce.order_items.commission_basis_points_snapshot IS
    'Immutable marketplace commission rate captured when the quote is created.';

REVOKE ALL ON commerce.order_shipping_addresses,commerce.order_fulfillments FROM PUBLIC;

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS(SELECT 1 FROM commerce.sales WHERE item_kind='product')
       OR EXISTS(SELECT 1 FROM commerce.order_fulfillments)
       OR EXISTS(SELECT 1 FROM commerce.order_shipping_addresses)
       OR EXISTS(SELECT 1 FROM commerce.product_entitlements WHERE order_item_id IS NOT NULL)
       OR EXISTS(SELECT 1 FROM commerce.inventory_reservations WHERE status IN ('held','consumed')) THEN
        RAISE EXCEPTION 'cannot rollback product fulfillment migration while product financial or delivery data exists';
    END IF;
END $$;
-- +goose StatementEnd

DROP TABLE commerce.order_fulfillments;
DROP TABLE commerce.order_shipping_addresses;

DROP INDEX commerce.commerce_inventory_reservations_product_committed_idx;
ALTER TABLE commerce.inventory_reservations
    DROP CONSTRAINT commerce_inventory_reservation_lifecycle_valid,
    DROP CONSTRAINT inventory_reservations_status_check,
    ALTER COLUMN expires_at SET NOT NULL,
    ADD CONSTRAINT inventory_reservations_status_check CHECK(status IN ('active','consumed','released','expired')),
    ADD CONSTRAINT commerce_inventory_reservation_lifecycle_valid CHECK(
        (status='active' AND consumed_at IS NULL AND released_at IS NULL)
        OR (status='consumed' AND consumed_at IS NOT NULL AND released_at IS NULL)
        OR (status IN ('released','expired') AND consumed_at IS NULL AND released_at IS NOT NULL)
    );
CREATE INDEX commerce_inventory_reservations_product_active_idx
    ON commerce.inventory_reservations(product_id,expires_at,id)
    WHERE status='active';

DROP INDEX commerce.commerce_product_entitlements_order_item_unique_idx;
ALTER TABLE commerce.product_entitlements DROP COLUMN IF EXISTS revoked_by, DROP COLUMN order_item_id;

DROP INDEX commerce.commerce_sales_product_sold_idx;
ALTER TABLE commerce.sales
    DROP CONSTRAINT commerce_sale_totals_consistent,
    DROP CONSTRAINT commerce_sale_target_valid,
    DROP CONSTRAINT commerce_sale_item_kind_valid,
    DROP COLUMN shipping_minor,
    DROP COLUMN product_type_snapshot,
    DROP COLUMN product_id,
    ADD CONSTRAINT commerce_sale_item_kind_valid CHECK(item_kind='course'),
    ADD CONSTRAINT commerce_sale_totals_consistent CHECK(
        discount_minor<=amount_minor
        AND total_minor=amount_minor-discount_minor+tax_minor
        AND seller_net_minor=total_minor-tax_minor-commission_minor
    );

ALTER TABLE commerce.order_items DROP COLUMN commission_basis_points_snapshot;
