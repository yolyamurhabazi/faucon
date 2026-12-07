-- +goose Up
CREATE SEQUENCE commerce.product_category_native_legacy_id_seq
    AS bigint INCREMENT BY -1 MINVALUE -9223372036854775807 MAXVALUE -1 START WITH -1;
CREATE SEQUENCE commerce.product_category_translation_native_legacy_id_seq
    AS bigint INCREMENT BY -1 MINVALUE -9223372036854775807 MAXVALUE -1 START WITH -1;

ALTER TABLE commerce.product_categories
    ALTER COLUMN id SET DEFAULT gen_random_uuid(),
    ALTER COLUMN legacy_id SET DEFAULT nextval('commerce.product_category_native_legacy_id_seq'),
    ADD COLUMN administration_version bigint NOT NULL DEFAULT 1 CHECK (administration_version > 0),
    ADD COLUMN created_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL;

ALTER TABLE commerce.product_category_translations
    ALTER COLUMN legacy_id SET DEFAULT nextval('commerce.product_category_translation_native_legacy_id_seq');

CREATE INDEX commerce_product_categories_administration_idx
    ON commerce.product_categories (parent_id, enabled, display_order, updated_at DESC, id DESC);

COMMENT ON COLUMN commerce.product_categories.administration_version IS
    'Optimistic concurrency token used by native store category administration.';

-- +goose Down
DROP INDEX IF EXISTS commerce.commerce_product_categories_administration_idx;
ALTER TABLE commerce.product_category_translations
    ALTER COLUMN legacy_id DROP DEFAULT;
ALTER TABLE commerce.product_categories
    ALTER COLUMN legacy_id DROP DEFAULT,
    ALTER COLUMN id DROP DEFAULT,
    DROP COLUMN IF EXISTS created_by,
    DROP COLUMN IF EXISTS administration_version;
DROP SEQUENCE IF EXISTS commerce.product_category_translation_native_legacy_id_seq;
DROP SEQUENCE IF EXISTS commerce.product_category_native_legacy_id_seq;
