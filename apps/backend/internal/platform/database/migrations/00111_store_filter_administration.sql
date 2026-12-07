-- +goose Up
-- Filtres de la boutique : même forme que les filtres pédagogiques de la
-- migration 00105, appliquée au catalogue produits. Le catalogue MySQL
-- certifie 0 ligne source pour les cinq tables remplacées.
CREATE SEQUENCE commerce.product_filter_native_legacy_id_seq AS bigint INCREMENT BY -1 MINVALUE -9223372036854775807 MAXVALUE -1 START WITH -1;
CREATE SEQUENCE commerce.product_filter_translation_native_legacy_id_seq AS bigint INCREMENT BY -1 MINVALUE -9223372036854775807 MAXVALUE -1 START WITH -1;
CREATE SEQUENCE commerce.product_filter_option_native_legacy_id_seq AS bigint INCREMENT BY -1 MINVALUE -9223372036854775807 MAXVALUE -1 START WITH -1;
CREATE SEQUENCE commerce.product_filter_option_translation_native_legacy_id_seq AS bigint INCREMENT BY -1 MINVALUE -9223372036854775807 MAXVALUE -1 START WITH -1;

CREATE TABLE commerce.product_filters (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE DEFAULT nextval('commerce.product_filter_native_legacy_id_seq'),
    -- RESTRICT : une catégorie qui porte un filtre reste indestructible, comme
    -- une catégorie qui porte un produit ou une mise en avant.
    category_id uuid NOT NULL REFERENCES commerce.product_categories(id) ON DELETE RESTRICT,
    administration_version bigint NOT NULL DEFAULT 1 CHECK (administration_version > 0),
    created_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE commerce.product_filter_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE DEFAULT nextval('commerce.product_filter_translation_native_legacy_id_seq'),
    filter_id uuid NOT NULL REFERENCES commerce.product_filters(id) ON DELETE CASCADE,
    locale varchar(12) NOT NULL CHECK (btrim(locale) <> ''),
    title varchar(255) NOT NULL CHECK (char_length(btrim(title)) BETWEEN 3 AND 255),
    UNIQUE (filter_id, locale)
);

CREATE TABLE commerce.product_filter_options (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE DEFAULT nextval('commerce.product_filter_option_native_legacy_id_seq'),
    filter_id uuid NOT NULL REFERENCES commerce.product_filters(id) ON DELETE CASCADE,
    display_order integer NOT NULL CHECK (display_order > 0),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT product_filter_options_order_unique UNIQUE (filter_id, display_order) DEFERRABLE INITIALLY IMMEDIATE
);

CREATE TABLE commerce.product_filter_option_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE DEFAULT nextval('commerce.product_filter_option_translation_native_legacy_id_seq'),
    option_id uuid NOT NULL REFERENCES commerce.product_filter_options(id) ON DELETE CASCADE,
    locale varchar(12) NOT NULL CHECK (btrim(locale) <> ''),
    title varchar(255) NOT NULL CHECK (char_length(btrim(title)) BETWEEN 1 AND 255),
    UNIQUE (option_id, locale)
);

-- Sélection d'une option par un produit. RESTRICT sur l'option : une option
-- choisie par un produit ne disparaît pas sous lui.
CREATE TABLE commerce.product_selected_filter_options (
    product_id uuid NOT NULL REFERENCES commerce.products(id) ON DELETE CASCADE,
    option_id uuid NOT NULL REFERENCES commerce.product_filter_options(id) ON DELETE RESTRICT,
    PRIMARY KEY (product_id, option_id)
);

CREATE INDEX commerce_product_filters_admin_idx ON commerce.product_filters(category_id, updated_at DESC, id DESC);
CREATE INDEX commerce_product_filter_options_filter_idx ON commerce.product_filter_options(filter_id, display_order, id);
CREATE INDEX commerce_product_selected_filter_options_option_idx ON commerce.product_selected_filter_options(option_id);

COMMENT ON TABLE commerce.product_filters IS 'Native replacement for the empty legacy product filters catalogue.';
COMMENT ON TABLE commerce.product_filter_options IS 'Ordered, translated values available for a store filter.';
COMMENT ON TABLE commerce.product_selected_filter_options IS 'Filter options chosen by a product.';

-- +goose Down
DROP INDEX IF EXISTS commerce.commerce_product_selected_filter_options_option_idx;
DROP INDEX IF EXISTS commerce.commerce_product_filter_options_filter_idx;
DROP INDEX IF EXISTS commerce.commerce_product_filters_admin_idx;
DROP TABLE IF EXISTS commerce.product_selected_filter_options;
DROP TABLE IF EXISTS commerce.product_filter_option_translations;
DROP TABLE IF EXISTS commerce.product_filter_options;
DROP TABLE IF EXISTS commerce.product_filter_translations;
DROP TABLE IF EXISTS commerce.product_filters;
DROP SEQUENCE IF EXISTS commerce.product_filter_option_translation_native_legacy_id_seq;
DROP SEQUENCE IF EXISTS commerce.product_filter_option_native_legacy_id_seq;
DROP SEQUENCE IF EXISTS commerce.product_filter_translation_native_legacy_id_seq;
DROP SEQUENCE IF EXISTS commerce.product_filter_native_legacy_id_seq;
