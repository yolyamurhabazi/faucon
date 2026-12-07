-- +goose Up
ALTER TABLE learning.assignment_attempts
    ALTER COLUMN legacy_id DROP NOT NULL,
    ADD COLUMN updated_at timestamptz,
    ADD COLUMN graded_at timestamptz,
    ADD COLUMN reviewed_by uuid REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    ADD COLUMN last_grade_request_id uuid;

UPDATE learning.assignment_attempts
SET updated_at = submitted_at,
    graded_at = CASE WHEN status IN ('passed', 'not_passed') THEN submitted_at ELSE NULL END,
    reviewed_by = CASE WHEN status IN ('passed', 'not_passed') THEN instructor_id ELSE NULL END;

ALTER TABLE learning.assignment_attempts
    ALTER COLUMN updated_at SET NOT NULL,
    ADD CONSTRAINT learning_assignment_attempts_status_valid
        CHECK (status IN ('not_submitted', 'pending', 'passed', 'not_passed')),
    ADD CONSTRAINT learning_assignment_attempts_grade_valid
        CHECK (grade IS NULL OR grade >= 0),
    ADD CONSTRAINT learning_assignment_attempts_review_valid
        CHECK (
            (status IN ('passed', 'not_passed') AND grade IS NOT NULL AND graded_at IS NOT NULL)
            OR status IN ('not_submitted', 'pending')
        );

CREATE UNIQUE INDEX learning_assignment_attempts_learner_idx
    ON learning.assignment_attempts (account_id, assignment_item_id);

CREATE UNIQUE INDEX learning_assignment_attempts_grade_request_idx
    ON learning.assignment_attempts (last_grade_request_id)
    WHERE last_grade_request_id IS NOT NULL;

CREATE TABLE learning.assignment_messages (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    assignment_attempt_id uuid NOT NULL REFERENCES learning.assignment_attempts(id) ON DELETE CASCADE,
    sender_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    message_kind varchar(32) NOT NULL,
    message text,
    file_title text,
    storage_disk varchar(32),
    storage_path text,
    original_name text,
    mime_type varchar(255),
    size_bytes bigint CHECK (size_bytes IS NULL OR size_bytes >= 0),
    checksum_sha256 char(64),
    scan_status varchar(24),
    client_request_id uuid,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK (message_kind IN ('learner_submission', 'instructor_feedback', 'comment')),
    CHECK (message IS NOT NULL OR storage_path IS NOT NULL),
    CHECK (message IS NULL OR length(message) <= 20000),
    CHECK (file_title IS NULL OR length(file_title) <= 255),
    CHECK (scan_status IS NULL OR scan_status IN ('pending', 'ready', 'rejected', 'unavailable')),
    CHECK (checksum_sha256 IS NULL OR checksum_sha256 ~ '^[0-9a-f]{64}$')
);

CREATE INDEX learning_assignment_messages_thread_idx
    ON learning.assignment_messages (assignment_attempt_id, created_at, id);

CREATE UNIQUE INDEX learning_assignment_messages_idempotency_idx
    ON learning.assignment_messages (assignment_attempt_id, sender_id, client_request_id)
    WHERE client_request_id IS NOT NULL;

COMMENT ON TABLE learning.assignment_messages IS
    'Private learner/instructor assignment thread. Attachment objects remain private and require an authorized download controller.';

REVOKE ALL ON learning.assignment_messages FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS learning.assignment_messages;
DROP INDEX IF EXISTS learning.learning_assignment_attempts_grade_request_idx;
DROP INDEX IF EXISTS learning.learning_assignment_attempts_learner_idx;

WITH native_attempts AS (
    SELECT id, row_number() OVER (ORDER BY submitted_at, id)::bigint AS ordinal
    FROM learning.assignment_attempts
    WHERE legacy_id IS NULL
), legacy_floor AS (
    SELECT LEAST(COALESCE(min(legacy_id), 0), 0)::bigint AS value
    FROM learning.assignment_attempts
    WHERE legacy_id IS NOT NULL
)
UPDATE learning.assignment_attempts attempt
SET legacy_id = legacy_floor.value - native_attempts.ordinal
FROM native_attempts, legacy_floor
WHERE attempt.id = native_attempts.id;

ALTER TABLE learning.assignment_attempts
    DROP CONSTRAINT IF EXISTS learning_assignment_attempts_review_valid,
    DROP CONSTRAINT IF EXISTS learning_assignment_attempts_grade_valid,
    DROP CONSTRAINT IF EXISTS learning_assignment_attempts_status_valid,
    DROP COLUMN IF EXISTS reviewed_by,
    DROP COLUMN IF EXISTS graded_at,
    DROP COLUMN IF EXISTS updated_at,
    DROP COLUMN IF EXISTS last_grade_request_id,
    ALTER COLUMN legacy_id SET NOT NULL;
