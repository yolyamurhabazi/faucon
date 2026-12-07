-- +goose Up
ALTER TABLE research.files
    ALTER COLUMN legacy_id DROP NOT NULL;

COMMENT ON COLUMN research.files.legacy_id IS
    'Nullable for files deposited natively through the Go/Next Research workflow; populated for imported Laravel files.';

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM research.files WHERE legacy_id IS NULL) THEN
        RAISE EXCEPTION 'cannot restore research.files.legacy_id NOT NULL while native Research files exist';
    END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE research.files
    ALTER COLUMN legacy_id SET NOT NULL;
