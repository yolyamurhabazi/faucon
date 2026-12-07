-- +goose Up
ALTER TABLE learning.quiz_attempt_answers
    ADD COLUMN reviewed_by uuid REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    ADD COLUMN review_feedback text,
    ADD COLUMN last_review_request_id uuid,
    ADD COLUMN updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    ADD CONSTRAINT learning_quiz_answer_feedback_length
        CHECK (review_feedback IS NULL OR length(review_feedback) <= 20000),
    ADD CONSTRAINT learning_quiz_answer_grade_bounds
        CHECK (
            awarded_grade IS NULL
            OR (awarded_grade >= -negative_grade AND awarded_grade <= max_grade)
        ),
    ADD CONSTRAINT learning_quiz_answer_review_consistent
        CHECK (
            (reviewed_at IS NULL AND reviewed_by IS NULL AND last_review_request_id IS NULL)
            OR reviewed_at IS NOT NULL
        );

CREATE UNIQUE INDEX learning_quiz_answer_review_request_idx
    ON learning.quiz_attempt_answers (last_review_request_id)
    WHERE last_review_request_id IS NOT NULL;

CREATE INDEX learning_quiz_descriptive_review_queue_idx
    ON learning.quiz_attempt_answers (created_at, attempt_id)
    WHERE reviewed_at IS NULL AND written_answer IS NOT NULL;

REVOKE ALL ON learning.quiz_attempt_answers FROM PUBLIC;

-- +goose Down
DROP INDEX IF EXISTS learning.learning_quiz_descriptive_review_queue_idx;
DROP INDEX IF EXISTS learning.learning_quiz_answer_review_request_idx;

ALTER TABLE learning.quiz_attempt_answers
    DROP CONSTRAINT IF EXISTS learning_quiz_answer_review_consistent,
    DROP CONSTRAINT IF EXISTS learning_quiz_answer_grade_bounds,
    DROP CONSTRAINT IF EXISTS learning_quiz_answer_feedback_length,
    DROP COLUMN IF EXISTS updated_at,
    DROP COLUMN IF EXISTS last_review_request_id,
    DROP COLUMN IF EXISTS review_feedback,
    DROP COLUMN IF EXISTS reviewed_by;
