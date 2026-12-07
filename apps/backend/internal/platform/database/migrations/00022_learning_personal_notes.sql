-- +goose Up
CREATE TABLE learning.personal_notes (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE CASCADE,
    course_id uuid NOT NULL REFERENCES learning.courses(id) ON DELETE CASCADE,
    chapter_item_id uuid NOT NULL REFERENCES learning.chapter_items(id) ON DELETE CASCADE,
    body text NOT NULL,
    attachment_original_name text,
    attachment_storage_disk varchar(32),
    attachment_storage_path text,
    attachment_mime_type varchar(255),
    attachment_size_bytes bigint CHECK (attachment_size_bytes IS NULL OR attachment_size_bytes >= 0),
    attachment_checksum_sha256 char(64),
    attachment_scan_status varchar(24),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (account_id, chapter_item_id),
    CHECK (length(btrim(body)) BETWEEN 1 AND 1000000),
    CHECK (attachment_checksum_sha256 IS NULL OR attachment_checksum_sha256 ~ '^[0-9a-f]{64}$'),
    CHECK (attachment_scan_status IS NULL OR attachment_scan_status IN ('pending', 'ready', 'rejected', 'unavailable')),
    CHECK (
        (attachment_original_name IS NULL AND attachment_storage_disk IS NULL AND attachment_storage_path IS NULL AND attachment_scan_status IS NULL)
        OR
        (attachment_original_name IS NOT NULL AND attachment_storage_disk IS NOT NULL AND attachment_storage_path IS NOT NULL AND attachment_scan_status IS NOT NULL)
    )
);

CREATE INDEX learning_personal_notes_account_idx
    ON learning.personal_notes (account_id, updated_at DESC, id);
CREATE INDEX learning_personal_notes_course_idx
    ON learning.personal_notes (account_id, course_id, updated_at DESC);

COMMENT ON TABLE learning.personal_notes IS
    'Private learner notes attached to an authorized course item. Attachment storage paths never cross the API boundary.';

REVOKE ALL ON learning.personal_notes FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS learning.personal_notes;
