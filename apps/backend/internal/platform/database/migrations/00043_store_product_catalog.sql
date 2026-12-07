-- +goose Up
CREATE TABLE commerce.product_categories (
    id uuid PRIMARY KEY,
    legacy_id bigint UNIQUE,
    parent_id uuid REFERENCES commerce.product_categories(id) ON DELETE SET NULL,
    slug text NOT NULL UNIQUE,
    icon text,
    display_order integer NOT NULL DEFAULT 0,
    enabled boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX commerce_product_categories_public_idx
    ON commerce.product_categories(enabled,display_order,id);

CREATE TABLE commerce.product_category_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    category_id uuid NOT NULL REFERENCES commerce.product_categories(id) ON DELETE CASCADE,
    locale varchar(12) NOT NULL,
    title text NOT NULL,
    subtitle text,
    bottom_seo_title text,
    bottom_seo_description text,
    UNIQUE(category_id,locale)
);

CREATE INDEX commerce_product_category_translations_search_idx
    ON commerce.product_category_translations USING gin ((title || ' ' || COALESCE(subtitle,'')) gin_trgm_ops);

CREATE TABLE commerce.products (
    id uuid PRIMARY KEY,
    legacy_id bigint UNIQUE,
    creator_account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    category_id uuid REFERENCES commerce.product_categories(id) ON DELETE SET NULL,
    slug text NOT NULL UNIQUE,
    product_type text NOT NULL CHECK(product_type IN ('virtual','physical')),
    status text NOT NULL CHECK(status IN ('active','pending','draft','inactive')),
    ordering_enabled boolean NOT NULL DEFAULT true,
    currency char(3) NOT NULL,
    price_minor bigint NOT NULL DEFAULT 0 CHECK(price_minor>=0),
    reward_points bigint CHECK(reward_points IS NULL OR reward_points>=0),
    unlimited_inventory boolean NOT NULL DEFAULT false,
    inventory integer CHECK(inventory IS NULL OR inventory>=0),
    inventory_warning integer CHECK(inventory_warning IS NULL OR inventory_warning>=0),
    sold_quantity integer NOT NULL DEFAULT 0 CHECK(sold_quantity>=0),
    delivery_fee_minor bigint CHECK(delivery_fee_minor IS NULL OR delivery_fee_minor>=0),
    delivery_estimated_days integer CHECK(delivery_estimated_days IS NULL OR delivery_estimated_days>=0),
    tax_basis_points integer CHECK(tax_basis_points IS NULL OR tax_basis_points BETWEEN 0 AND 10000),
    commission_basis_points integer CHECK(commission_basis_points IS NULL OR commission_basis_points BETWEEN 0 AND 10000),
    rating numeric(3,2) NOT NULL DEFAULT 0 CHECK(rating BETWEEN 0 AND 5),
    review_count integer NOT NULL DEFAULT 0 CHECK(review_count>=0),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    deleted_at timestamptz,
    CONSTRAINT commerce_products_currency_valid CHECK(currency=upper(currency) AND currency~'^[A-Z]{3}$'),
    CONSTRAINT commerce_products_inventory_valid CHECK(unlimited_inventory OR inventory IS NOT NULL)
);

CREATE INDEX commerce_products_public_idx
    ON commerce.products(status,ordering_enabled,created_at DESC,id)
    WHERE deleted_at IS NULL;
CREATE INDEX commerce_products_category_idx
    ON commerce.products(category_id,status,created_at DESC,id)
    WHERE deleted_at IS NULL;

CREATE TABLE commerce.product_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    product_id uuid NOT NULL REFERENCES commerce.products(id) ON DELETE CASCADE,
    locale varchar(12) NOT NULL,
    title text NOT NULL,
    summary text,
    description text,
    seo_description text,
    UNIQUE(product_id,locale)
);

CREATE INDEX commerce_product_translations_search_idx
    ON commerce.product_translations USING gin ((title || ' ' || COALESCE(summary,'') || ' ' || COALESCE(description,'')) gin_trgm_ops);

CREATE TABLE commerce.product_media (
    id uuid PRIMARY KEY,
    legacy_id bigint UNIQUE,
    product_id uuid NOT NULL REFERENCES commerce.products(id) ON DELETE CASCADE,
    media_type text NOT NULL CHECK(media_type IN ('thumbnail','image','video')),
    path text NOT NULL CHECK(btrim(path)<>''),
    display_order integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX commerce_product_media_product_idx
    ON commerce.product_media(product_id,media_type,display_order,id);

-- +goose Down
DROP TABLE IF EXISTS commerce.product_media;
DROP TABLE IF EXISTS commerce.product_translations;
DROP TABLE IF EXISTS commerce.products;
DROP TABLE IF EXISTS commerce.product_category_translations;
DROP TABLE IF EXISTS commerce.product_categories;
