-- +goose Up
CREATE SEQUENCE content.trending_category_native_legacy_id_seq
    AS bigint INCREMENT BY -1 MINVALUE -9223372036854775807 MAXVALUE -1 START WITH -1;

CREATE TABLE content.trending_categories (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE DEFAULT nextval('content.trending_category_native_legacy_id_seq'),
    category_id uuid NOT NULL REFERENCES learning.categories(id) ON DELETE RESTRICT,
    icon varchar(255) NOT NULL CHECK (char_length(btrim(icon)) BETWEEN 1 AND 255),
    color varchar(32) NOT NULL CHECK (color ~ '^#[0-9A-Fa-f]{6}$'),
    administration_version bigint NOT NULL DEFAULT 1 CHECK (administration_version > 0),
    created_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX content_trending_categories_catalog_idx
    ON content.trending_categories (created_at DESC, id DESC);
CREATE INDEX content_trending_categories_category_idx
    ON content.trending_categories (category_id, created_at DESC);

COMMENT ON TABLE content.trending_categories IS 'Governed discovery highlights replacing the empty legacy trend_categories table.';
COMMENT ON COLUMN content.trending_categories.administration_version IS 'Optimistic concurrency token for native trending-category administration.';

-- +goose Down
DROP TABLE IF EXISTS content.trending_categories;
DROP SEQUENCE IF EXISTS content.trending_category_native_legacy_id_seq;
