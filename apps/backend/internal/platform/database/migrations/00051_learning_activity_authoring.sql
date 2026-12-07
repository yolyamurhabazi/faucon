-- +goose Up
ALTER TABLE learning.live_sessions ALTER COLUMN legacy_id DROP NOT NULL;
ALTER TABLE learning.live_session_translations ALTER COLUMN legacy_id DROP NOT NULL;
ALTER TABLE learning.quizzes ALTER COLUMN legacy_id DROP NOT NULL;
ALTER TABLE learning.quiz_translations ALTER COLUMN legacy_id DROP NOT NULL;
ALTER TABLE learning.quiz_questions ALTER COLUMN legacy_id DROP NOT NULL;
ALTER TABLE learning.quiz_question_translations ALTER COLUMN legacy_id DROP NOT NULL;
ALTER TABLE learning.quiz_answers ALTER COLUMN legacy_id DROP NOT NULL;
ALTER TABLE learning.quiz_answer_translations ALTER COLUMN legacy_id DROP NOT NULL;
ALTER TABLE learning.assignments ALTER COLUMN legacy_id DROP NOT NULL;
ALTER TABLE learning.assignment_translations ALTER COLUMN legacy_id DROP NOT NULL;

ALTER TABLE learning.assignments
    ADD COLUMN updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP;

ALTER TABLE learning.live_sessions
    ADD CONSTRAINT learning_live_sessions_status_valid
    CHECK (status IN ('active', 'inactive')) NOT VALID;
ALTER TABLE learning.live_sessions VALIDATE CONSTRAINT learning_live_sessions_status_valid;

ALTER TABLE learning.quizzes
    ADD CONSTRAINT learning_quizzes_status_valid
    CHECK (status IN ('active', 'inactive')) NOT VALID;
ALTER TABLE learning.quizzes VALIDATE CONSTRAINT learning_quizzes_status_valid;

ALTER TABLE learning.assignments
    ADD CONSTRAINT learning_assignments_status_valid
    CHECK (status IN ('active', 'inactive')) NOT VALID;
ALTER TABLE learning.assignments VALIDATE CONSTRAINT learning_assignments_status_valid;

ALTER TABLE learning.quiz_questions
    ADD CONSTRAINT learning_quiz_questions_type_valid
    CHECK (question_type IN ('multiple', 'descriptive', 'true_false')) NOT VALID;
ALTER TABLE learning.quiz_questions VALIDATE CONSTRAINT learning_quiz_questions_type_valid;

CREATE INDEX learning_live_sessions_active_idx
    ON learning.live_sessions (chapter_item_id, scheduled_at)
    WHERE status = 'active' AND deleted_at IS NULL;
CREATE INDEX learning_quizzes_active_idx
    ON learning.quizzes (chapter_item_id)
    WHERE status = 'active';
CREATE INDEX learning_assignments_active_idx
    ON learning.assignments (chapter_item_id)
    WHERE status = 'active';

-- +goose Down
DROP INDEX IF EXISTS learning.learning_assignments_active_idx;
DROP INDEX IF EXISTS learning.learning_quizzes_active_idx;
DROP INDEX IF EXISTS learning.learning_live_sessions_active_idx;

ALTER TABLE learning.quiz_questions DROP CONSTRAINT IF EXISTS learning_quiz_questions_type_valid;
ALTER TABLE learning.assignments DROP CONSTRAINT IF EXISTS learning_assignments_status_valid;
ALTER TABLE learning.quizzes DROP CONSTRAINT IF EXISTS learning_quizzes_status_valid;
ALTER TABLE learning.live_sessions DROP CONSTRAINT IF EXISTS learning_live_sessions_status_valid;

DELETE FROM learning.quiz_answer_translations WHERE legacy_id IS NULL;
DELETE FROM learning.quiz_answers WHERE legacy_id IS NULL;
DELETE FROM learning.quiz_question_translations WHERE legacy_id IS NULL;
DELETE FROM learning.quiz_questions WHERE legacy_id IS NULL;
DELETE FROM learning.assignment_translations WHERE legacy_id IS NULL;
DELETE FROM learning.assignments WHERE legacy_id IS NULL;
DELETE FROM learning.quiz_translations WHERE legacy_id IS NULL;
DELETE FROM learning.quizzes WHERE legacy_id IS NULL;
DELETE FROM learning.live_session_translations WHERE legacy_id IS NULL;
DELETE FROM learning.live_sessions WHERE legacy_id IS NULL;

ALTER TABLE learning.assignments DROP COLUMN IF EXISTS updated_at;

ALTER TABLE learning.assignment_translations ALTER COLUMN legacy_id SET NOT NULL;
ALTER TABLE learning.assignments ALTER COLUMN legacy_id SET NOT NULL;
ALTER TABLE learning.quiz_answer_translations ALTER COLUMN legacy_id SET NOT NULL;
ALTER TABLE learning.quiz_answers ALTER COLUMN legacy_id SET NOT NULL;
ALTER TABLE learning.quiz_question_translations ALTER COLUMN legacy_id SET NOT NULL;
ALTER TABLE learning.quiz_questions ALTER COLUMN legacy_id SET NOT NULL;
ALTER TABLE learning.quiz_translations ALTER COLUMN legacy_id SET NOT NULL;
ALTER TABLE learning.quizzes ALTER COLUMN legacy_id SET NOT NULL;
ALTER TABLE learning.live_session_translations ALTER COLUMN legacy_id SET NOT NULL;
ALTER TABLE learning.live_sessions ALTER COLUMN legacy_id SET NOT NULL;
