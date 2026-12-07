-- +goose Up
CREATE SEQUENCE learning.category_native_legacy_id_seq
    AS bigint INCREMENT BY -1 MINVALUE -9223372036854775807 MAXVALUE -1 START WITH -1;
CREATE SEQUENCE learning.category_translation_native_legacy_id_seq
    AS bigint INCREMENT BY -1 MINVALUE -9223372036854775807 MAXVALUE -1 START WITH -1;

ALTER TABLE learning.categories
    ALTER COLUMN legacy_id SET DEFAULT nextval('learning.category_native_legacy_id_seq'),
    ADD COLUMN administration_version bigint NOT NULL DEFAULT 1 CHECK (administration_version > 0),
    ADD COLUMN created_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL;

ALTER TABLE learning.category_translations
    ALTER COLUMN legacy_id SET DEFAULT nextval('learning.category_translation_native_legacy_id_seq');

CREATE INDEX learning_categories_administration_idx
    ON learning.categories (parent_id, enabled, display_order, updated_at DESC, id DESC);

COMMENT ON COLUMN learning.categories.administration_version IS
    'Optimistic concurrency token used by native category administration.';

-- +goose Down
DROP INDEX IF EXISTS learning.learning_categories_administration_idx;
ALTER TABLE learning.category_translations
    ALTER COLUMN legacy_id DROP DEFAULT;
ALTER TABLE learning.categories
    ALTER COLUMN legacy_id DROP DEFAULT,
    DROP COLUMN IF EXISTS created_by,
    DROP COLUMN IF EXISTS administration_version;
DROP SEQUENCE IF EXISTS learning.category_translation_native_legacy_id_seq;
DROP SEQUENCE IF EXISTS learning.category_native_legacy_id_seq;
