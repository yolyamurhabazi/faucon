-- +goose Up
ALTER TABLE commerce.products
    ADD COLUMN submitted_at timestamptz,
    ADD COLUMN published_at timestamptz,
    ADD COLUMN moderated_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    ADD COLUMN moderation_note text;

UPDATE commerce.products
SET published_at = created_at
WHERE status = 'active' AND published_at IS NULL;

ALTER TABLE commerce.products
    ADD CONSTRAINT commerce_products_publication_consistent
    CHECK (
        (status = 'active' AND published_at IS NOT NULL)
        OR status <> 'active'
    ),
    ADD CONSTRAINT commerce_products_moderation_note_bounded
    CHECK (moderation_note IS NULL OR char_length(moderation_note) <= 2000);

CREATE INDEX commerce_products_creator_updated_idx
    ON commerce.products(creator_account_id,updated_at DESC,id)
    WHERE deleted_at IS NULL;

CREATE INDEX commerce_products_moderation_queue_idx
    ON commerce.products(status,submitted_at,id)
    WHERE deleted_at IS NULL AND status = 'pending';

CREATE UNIQUE INDEX commerce_products_slug_lower_unique_idx
    ON commerce.products(lower(slug))
    WHERE deleted_at IS NULL;

COMMENT ON COLUMN commerce.products.submitted_at IS
    'Last time the owner submitted this product for documentary moderation.';
COMMENT ON COLUMN commerce.products.published_at IS
    'First-class publication state. Public catalogue visibility requires active status and this timestamp.';
COMMENT ON COLUMN commerce.products.moderation_note IS
    'Bounded moderation feedback. It must never contain credentials or private identity documents.';

-- +goose Down
DROP INDEX IF EXISTS commerce.commerce_products_slug_lower_unique_idx;
DROP INDEX IF EXISTS commerce.commerce_products_moderation_queue_idx;
DROP INDEX IF EXISTS commerce.commerce_products_creator_updated_idx;

ALTER TABLE commerce.products
    DROP CONSTRAINT IF EXISTS commerce_products_moderation_note_bounded,
    DROP CONSTRAINT IF EXISTS commerce_products_publication_consistent,
    DROP COLUMN IF EXISTS moderation_note,
    DROP COLUMN IF EXISTS moderated_by,
    DROP COLUMN IF EXISTS published_at,
    DROP COLUMN IF EXISTS submitted_at;
