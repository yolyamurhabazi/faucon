-- +goose Up
CREATE TABLE learning.assignment_resources (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    assignment_item_id uuid NOT NULL REFERENCES learning.assignments(chapter_item_id) ON DELETE CASCADE,
    creator_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    title text NOT NULL,
    storage_disk varchar(32) NOT NULL,
    storage_path text NOT NULL,
    original_name text NOT NULL,
    mime_type varchar(255),
    size_bytes bigint CHECK (size_bytes IS NULL OR size_bytes >= 0),
    checksum_sha256 char(64),
    scan_status varchar(24) NOT NULL DEFAULT 'pending',
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK (length(title) BETWEEN 1 AND 255),
    CHECK (length(original_name) BETWEEN 1 AND 255),
    CHECK (scan_status IN ('pending', 'ready', 'rejected', 'unavailable')),
    CHECK (checksum_sha256 IS NULL OR checksum_sha256 ~ '^[0-9a-f]{64}$')
);

CREATE INDEX learning_assignment_resources_item_idx
    ON learning.assignment_resources (assignment_item_id, created_at, id);

CREATE INDEX learning_assignment_resources_ready_idx
    ON learning.assignment_resources (assignment_item_id, id)
    WHERE scan_status = 'ready';

COMMENT ON TABLE learning.assignment_resources IS
    'Private files supplied with an assignment. Objects are served only after an authorization check.';

REVOKE ALL ON learning.assignment_resources FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS learning.assignment_resources;
