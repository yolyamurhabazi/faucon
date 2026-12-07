-- +goose Up
ALTER TABLE identity.accounts
    ADD COLUMN administration_version bigint NOT NULL DEFAULT 1
        CHECK (administration_version > 0);

CREATE INDEX accounts_admin_created_idx
    ON identity.accounts (created_at DESC, id)
    WHERE deleted_at IS NULL;

CREATE INDEX accounts_admin_display_name_trgm_idx
    ON identity.accounts USING gin (display_name gin_trgm_ops)
    WHERE deleted_at IS NULL;

CREATE INDEX accounts_admin_email_trgm_idx
    ON identity.accounts USING gin ((email::text) gin_trgm_ops)
    WHERE deleted_at IS NULL AND email IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS identity.accounts_admin_email_trgm_idx;
DROP INDEX IF EXISTS identity.accounts_admin_display_name_trgm_idx;
DROP INDEX IF EXISTS identity.accounts_admin_created_idx;

ALTER TABLE identity.accounts
    DROP COLUMN IF EXISTS administration_version;
