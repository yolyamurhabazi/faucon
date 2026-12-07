-- +goose Up
-- Spécifications de la boutique. Le catalogue MySQL certifie 0 ligne source
-- pour les huit tables remplacées.
--
-- Deux familles cohabitent ici volontairement :
--   * le catalogue administrable (specifications, traductions, catégories,
--     valeurs multiples et leurs traductions), objet de la tranche T3 ;
--   * la sélection par produit (selected_specifications et ses deux tables
--     filles), dont les écrans relèvent de l'administration des produits en
--     T8. Elles sont créées dès maintenant parce qu'elles sont la cible des
--     protections : une spécification ou une valeur choisie par un produit ne
--     doit pas pouvoir disparaître sous lui.
CREATE SEQUENCE commerce.product_specification_native_legacy_id_seq AS bigint INCREMENT BY -1 MINVALUE -9223372036854775807 MAXVALUE -1 START WITH -1;
CREATE SEQUENCE commerce.product_specification_translation_native_legacy_id_seq AS bigint INCREMENT BY -1 MINVALUE -9223372036854775807 MAXVALUE -1 START WITH -1;
CREATE SEQUENCE commerce.product_specification_multi_value_native_legacy_id_seq AS bigint INCREMENT BY -1 MINVALUE -9223372036854775807 MAXVALUE -1 START WITH -1;
CREATE SEQUENCE commerce.product_specification_multi_value_translation_native_legacy_id_seq AS bigint INCREMENT BY -1 MINVALUE -9223372036854775807 MAXVALUE -1 START WITH -1;
CREATE SEQUENCE commerce.product_selected_specification_native_legacy_id_seq AS bigint INCREMENT BY -1 MINVALUE -9223372036854775807 MAXVALUE -1 START WITH -1;
CREATE SEQUENCE commerce.product_selected_specification_translation_native_legacy_id_seq AS bigint INCREMENT BY -1 MINVALUE -9223372036854775807 MAXVALUE -1 START WITH -1;

CREATE TABLE commerce.product_specifications (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE DEFAULT nextval('commerce.product_specification_native_legacy_id_seq'),
    input_type text NOT NULL CHECK (input_type IN ('textarea', 'multi_value')),
    administration_version bigint NOT NULL DEFAULT 1 CHECK (administration_version > 0),
    created_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE commerce.product_specification_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE DEFAULT nextval('commerce.product_specification_translation_native_legacy_id_seq'),
    specification_id uuid NOT NULL REFERENCES commerce.product_specifications(id) ON DELETE CASCADE,
    locale varchar(12) NOT NULL CHECK (btrim(locale) <> ''),
    title varchar(255) NOT NULL CHECK (char_length(btrim(title)) BETWEEN 2 AND 255),
    UNIQUE (specification_id, locale)
);

-- Une spécification s'applique à une ou plusieurs catégories boutique.
-- RESTRICT : une catégorie rattachée à une spécification reste indestructible.
CREATE TABLE commerce.product_specification_categories (
    specification_id uuid NOT NULL REFERENCES commerce.product_specifications(id) ON DELETE CASCADE,
    category_id uuid NOT NULL REFERENCES commerce.product_categories(id) ON DELETE RESTRICT,
    PRIMARY KEY (specification_id, category_id)
);

CREATE TABLE commerce.product_specification_multi_values (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE DEFAULT nextval('commerce.product_specification_multi_value_native_legacy_id_seq'),
    specification_id uuid NOT NULL REFERENCES commerce.product_specifications(id) ON DELETE CASCADE,
    display_order integer NOT NULL CHECK (display_order > 0),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT product_specification_multi_values_order_unique UNIQUE (specification_id, display_order) DEFERRABLE INITIALLY IMMEDIATE
);

CREATE TABLE commerce.product_specification_multi_value_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE DEFAULT nextval('commerce.product_specification_multi_value_translation_native_legacy_id_seq'),
    multi_value_id uuid NOT NULL REFERENCES commerce.product_specification_multi_values(id) ON DELETE CASCADE,
    locale varchar(12) NOT NULL CHECK (btrim(locale) <> ''),
    title varchar(255) NOT NULL CHECK (char_length(btrim(title)) BETWEEN 1 AND 255),
    UNIQUE (multi_value_id, locale)
);

-- Sélection par produit. Écrans en T8, protections dès maintenant.
CREATE TABLE commerce.product_selected_specifications (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE DEFAULT nextval('commerce.product_selected_specification_native_legacy_id_seq'),
    product_id uuid NOT NULL REFERENCES commerce.products(id) ON DELETE CASCADE,
    specification_id uuid NOT NULL REFERENCES commerce.product_specifications(id) ON DELETE RESTRICT,
    input_type text NOT NULL CHECK (input_type IN ('textarea', 'multi_value')),
    allow_selection boolean NOT NULL DEFAULT false,
    display_order integer CHECK (display_order IS NULL OR display_order > 0),
    enabled boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT product_selected_specification_unique UNIQUE (product_id, specification_id)
);

CREATE TABLE commerce.product_selected_specification_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE DEFAULT nextval('commerce.product_selected_specification_translation_native_legacy_id_seq'),
    selected_specification_id uuid NOT NULL REFERENCES commerce.product_selected_specifications(id) ON DELETE CASCADE,
    locale varchar(12) NOT NULL CHECK (btrim(locale) <> ''),
    value text NOT NULL CHECK (btrim(value) <> ''),
    UNIQUE (selected_specification_id, locale)
);

CREATE TABLE commerce.product_selected_specification_multi_values (
    selected_specification_id uuid NOT NULL REFERENCES commerce.product_selected_specifications(id) ON DELETE CASCADE,
    multi_value_id uuid NOT NULL REFERENCES commerce.product_specification_multi_values(id) ON DELETE RESTRICT,
    PRIMARY KEY (selected_specification_id, multi_value_id)
);

CREATE INDEX commerce_product_specifications_admin_idx ON commerce.product_specifications(input_type, updated_at DESC, id DESC);
CREATE INDEX commerce_product_specification_categories_category_idx ON commerce.product_specification_categories(category_id);
CREATE INDEX commerce_product_specification_multi_values_spec_idx ON commerce.product_specification_multi_values(specification_id, display_order, id);
CREATE INDEX commerce_product_selected_specifications_product_idx ON commerce.product_selected_specifications(product_id, display_order NULLS LAST, id);
CREATE INDEX commerce_product_selected_specifications_spec_idx ON commerce.product_selected_specifications(specification_id);
CREATE INDEX commerce_product_selected_specification_multi_values_value_idx ON commerce.product_selected_specification_multi_values(multi_value_id);

COMMENT ON TABLE commerce.product_specifications IS 'Native replacement for the empty legacy product specifications catalogue.';
COMMENT ON COLUMN commerce.product_specifications.input_type IS 'textarea = free text per product, multi_value = pick from the declared values.';
COMMENT ON TABLE commerce.product_selected_specifications IS 'Per-product specification values. Administered by the product screens (T8).';

-- +goose Down
DROP INDEX IF EXISTS commerce.commerce_product_selected_specification_multi_values_value_idx;
DROP INDEX IF EXISTS commerce.commerce_product_selected_specifications_spec_idx;
DROP INDEX IF EXISTS commerce.commerce_product_selected_specifications_product_idx;
DROP INDEX IF EXISTS commerce.commerce_product_specification_multi_values_spec_idx;
DROP INDEX IF EXISTS commerce.commerce_product_specification_categories_category_idx;
DROP INDEX IF EXISTS commerce.commerce_product_specifications_admin_idx;
DROP TABLE IF EXISTS commerce.product_selected_specification_multi_values;
DROP TABLE IF EXISTS commerce.product_selected_specification_translations;
DROP TABLE IF EXISTS commerce.product_selected_specifications;
DROP TABLE IF EXISTS commerce.product_specification_multi_value_translations;
DROP TABLE IF EXISTS commerce.product_specification_multi_values;
DROP TABLE IF EXISTS commerce.product_specification_categories;
DROP TABLE IF EXISTS commerce.product_specification_translations;
DROP TABLE IF EXISTS commerce.product_specifications;
DROP SEQUENCE IF EXISTS commerce.product_selected_specification_translation_native_legacy_id_seq;
DROP SEQUENCE IF EXISTS commerce.product_selected_specification_native_legacy_id_seq;
DROP SEQUENCE IF EXISTS commerce.product_specification_multi_value_translation_native_legacy_id_seq;
DROP SEQUENCE IF EXISTS commerce.product_specification_multi_value_native_legacy_id_seq;
DROP SEQUENCE IF EXISTS commerce.product_specification_translation_native_legacy_id_seq;
DROP SEQUENCE IF EXISTS commerce.product_specification_native_legacy_id_seq;
