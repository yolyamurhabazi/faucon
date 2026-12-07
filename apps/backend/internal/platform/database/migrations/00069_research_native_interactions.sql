-- +goose Up
ALTER TABLE research.comments
    ALTER COLUMN legacy_id DROP NOT NULL;

ALTER TABLE research.reactions
    ALTER COLUMN legacy_id DROP NOT NULL;

ALTER TABLE research.bookmarks
    ALTER COLUMN legacy_id DROP NOT NULL;

COMMENT ON COLUMN research.comments.legacy_id IS
    'Nullable for comments created natively through the Go/Next Research discussion; populated for imported Laravel comments.';
COMMENT ON COLUMN research.reactions.legacy_id IS
    'Nullable for reactions created natively through Go; populated for imported Laravel reactions.';
COMMENT ON COLUMN research.bookmarks.legacy_id IS
    'Nullable for bookmarks created natively through Go; populated for imported Laravel bookmarks.';

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM research.comments WHERE legacy_id IS NULL)
       OR EXISTS (SELECT 1 FROM research.reactions WHERE legacy_id IS NULL)
       OR EXISTS (SELECT 1 FROM research.bookmarks WHERE legacy_id IS NULL) THEN
        RAISE EXCEPTION 'cannot restore Research interaction legacy identifiers while native rows exist';
    END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE research.comments
    ALTER COLUMN legacy_id SET NOT NULL;
ALTER TABLE research.reactions
    ALTER COLUMN legacy_id SET NOT NULL;
ALTER TABLE research.bookmarks
    ALTER COLUMN legacy_id SET NOT NULL;
