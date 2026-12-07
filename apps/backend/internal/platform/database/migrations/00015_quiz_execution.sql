-- +goose Up
ALTER TABLE learning.quiz_attempts
    ALTER COLUMN legacy_id DROP NOT NULL,
    ALTER COLUMN submitted_at DROP NOT NULL,
    ADD COLUMN attempt_number integer,
    ADD COLUMN started_at timestamptz,
    ADD COLUMN expires_at timestamptz,
    ADD COLUMN completed_at timestamptz;

UPDATE learning.quiz_attempts attempt
SET started_at = attempt.submitted_at,
    completed_at = attempt.submitted_at,
    attempt_number = numbered.attempt_number
FROM (
    SELECT id,
           row_number() OVER (
               PARTITION BY account_id, quiz_item_id
               ORDER BY submitted_at, id
           )::integer AS attempt_number
    FROM learning.quiz_attempts
) numbered
WHERE numbered.id = attempt.id;

ALTER TABLE learning.quiz_attempts
    ALTER COLUMN started_at SET NOT NULL,
    ALTER COLUMN attempt_number SET NOT NULL,
    ADD CONSTRAINT learning_quiz_attempts_attempt_number_positive
        CHECK (attempt_number > 0),
    ADD CONSTRAINT learning_quiz_attempts_status_valid
        CHECK (status IN ('in_progress', 'waiting', 'passed', 'failed', 'expired')),
    ADD CONSTRAINT learning_quiz_attempts_expiry_valid
        CHECK (expires_at IS NULL OR expires_at >= started_at),
    ADD CONSTRAINT learning_quiz_attempts_submission_valid
        CHECK (
            (status = 'in_progress' AND submitted_at IS NULL AND completed_at IS NULL)
            OR (status <> 'in_progress' AND completed_at IS NOT NULL)
        );

CREATE UNIQUE INDEX learning_quiz_attempts_number_idx
    ON learning.quiz_attempts (account_id, quiz_item_id, attempt_number);

CREATE UNIQUE INDEX learning_quiz_attempts_single_open_idx
    ON learning.quiz_attempts (account_id, quiz_item_id)
    WHERE status = 'in_progress';

CREATE TABLE learning.quiz_attempt_questions (
    attempt_id uuid NOT NULL REFERENCES learning.quiz_attempts(id) ON DELETE CASCADE,
    question_id uuid NOT NULL REFERENCES learning.quiz_questions(id) ON DELETE RESTRICT,
    display_order integer NOT NULL CHECK (display_order >= 0),
    PRIMARY KEY (attempt_id, question_id),
    UNIQUE (attempt_id, display_order)
);

COMMENT ON TABLE learning.quiz_attempt_questions IS
    'Immutable question selection for one attempt. Correct answers are deliberately not copied here.';

CREATE TABLE learning.quiz_attempt_answers (
    attempt_id uuid NOT NULL REFERENCES learning.quiz_attempts(id) ON DELETE CASCADE,
    question_id uuid NOT NULL,
    selected_answer_id uuid REFERENCES learning.quiz_answers(id) ON DELETE RESTRICT,
    written_answer text,
    is_correct boolean,
    awarded_grade numeric(8,2),
    max_grade numeric(8,2) NOT NULL,
    negative_grade numeric(8,2) NOT NULL DEFAULT 0,
    reviewed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (attempt_id, question_id),
    FOREIGN KEY (attempt_id, question_id)
        REFERENCES learning.quiz_attempt_questions(attempt_id, question_id) ON DELETE CASCADE,
    CHECK (selected_answer_id IS NOT NULL OR written_answer IS NOT NULL),
    CHECK (written_answer IS NULL OR length(written_answer) <= 20000)
);

CREATE INDEX learning_quiz_attempt_answers_review_idx
    ON learning.quiz_attempt_answers (attempt_id)
    WHERE reviewed_at IS NULL AND awarded_grade IS NULL;

REVOKE ALL ON learning.quiz_attempt_questions, learning.quiz_attempt_answers FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS learning.quiz_attempt_answers;
DROP TABLE IF EXISTS learning.quiz_attempt_questions;
DROP INDEX IF EXISTS learning.learning_quiz_attempts_single_open_idx;
DROP INDEX IF EXISTS learning.learning_quiz_attempts_number_idx;
WITH native_attempts AS (
    SELECT id, row_number() OVER (ORDER BY started_at, id)::bigint AS ordinal
    FROM learning.quiz_attempts
    WHERE legacy_id IS NULL
), legacy_floor AS (
    SELECT LEAST(COALESCE(min(legacy_id), 0), 0)::bigint AS value
    FROM learning.quiz_attempts
    WHERE legacy_id IS NOT NULL
)
UPDATE learning.quiz_attempts attempt
SET legacy_id = legacy_floor.value - native_attempts.ordinal,
    submitted_at = COALESCE(attempt.submitted_at, attempt.completed_at, attempt.started_at),
    completed_at = COALESCE(attempt.completed_at, attempt.submitted_at, attempt.started_at),
    status = CASE WHEN attempt.status = 'in_progress' THEN 'expired' ELSE attempt.status END
FROM native_attempts, legacy_floor
WHERE attempt.id = native_attempts.id;
ALTER TABLE learning.quiz_attempts
    DROP CONSTRAINT IF EXISTS learning_quiz_attempts_submission_valid,
    DROP CONSTRAINT IF EXISTS learning_quiz_attempts_expiry_valid,
    DROP CONSTRAINT IF EXISTS learning_quiz_attempts_status_valid,
    DROP CONSTRAINT IF EXISTS learning_quiz_attempts_attempt_number_positive,
    DROP COLUMN IF EXISTS completed_at,
    DROP COLUMN IF EXISTS expires_at,
    DROP COLUMN IF EXISTS started_at,
    DROP COLUMN IF EXISTS attempt_number;
ALTER TABLE learning.quiz_attempts
    ALTER COLUMN submitted_at SET NOT NULL,
    ALTER COLUMN legacy_id SET NOT NULL;
