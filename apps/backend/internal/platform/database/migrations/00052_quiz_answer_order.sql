-- +goose Up
ALTER TABLE learning.quiz_answers
    ADD COLUMN display_order integer NOT NULL DEFAULT 0;

WITH ordered AS (
    SELECT id,
           row_number() OVER (PARTITION BY question_id ORDER BY created_at, id)::integer * 10 AS position
    FROM learning.quiz_answers
)
UPDATE learning.quiz_answers answer
SET display_order = ordered.position
FROM ordered
WHERE ordered.id = answer.id;

ALTER TABLE learning.quiz_answers
    ADD CONSTRAINT learning_quiz_answers_display_order_valid
    CHECK (display_order >= 0) NOT VALID;
ALTER TABLE learning.quiz_answers VALIDATE CONSTRAINT learning_quiz_answers_display_order_valid;

CREATE INDEX learning_quiz_answers_question_order_idx
    ON learning.quiz_answers (question_id, display_order, id);

-- +goose Down
DROP INDEX IF EXISTS learning.learning_quiz_answers_question_order_idx;
ALTER TABLE learning.quiz_answers
    DROP CONSTRAINT IF EXISTS learning_quiz_answers_display_order_valid;
ALTER TABLE learning.quiz_answers
    DROP COLUMN IF EXISTS display_order;
