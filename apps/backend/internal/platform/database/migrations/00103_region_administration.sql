-- +goose Up
ALTER TABLE platform.regions
    ADD COLUMN administration_version bigint NOT NULL DEFAULT 1 CHECK (administration_version > 0),
    ADD COLUMN created_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    ADD COLUMN updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP;

CREATE INDEX platform_regions_administration_search_idx
    ON platform.regions (region_type, lower(title), created_at DESC, id DESC);

COMMENT ON COLUMN platform.regions.administration_version IS
    'Optimistic concurrency token used by native region administration.';

-- +goose Down
DROP INDEX IF EXISTS platform.platform_regions_administration_search_idx;
ALTER TABLE platform.regions
    DROP COLUMN IF EXISTS updated_at,
    DROP COLUMN IF EXISTS created_by,
    DROP COLUMN IF EXISTS administration_version;
