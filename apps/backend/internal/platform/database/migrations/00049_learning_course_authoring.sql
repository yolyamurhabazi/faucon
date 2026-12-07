-- +goose Up
-- Native Go/Next authoring rows do not have a Laravel identifier. Imported
-- rows keep their unique legacy id while newly authored rows use UUIDs only.
ALTER TABLE learning.courses
    ALTER COLUMN legacy_id DROP NOT NULL;

ALTER TABLE learning.course_translations
    ALTER COLUMN legacy_id DROP NOT NULL;

ALTER TABLE learning.courses
    ADD CONSTRAINT learning_courses_type_check
        CHECK (type IN ('course','webinar','text_lesson')) NOT VALID,
    ADD CONSTRAINT learning_courses_status_check
        CHECK (status IN ('active','pending','is_draft','inactive')) NOT VALID,
    ADD CONSTRAINT learning_courses_currency_check
        CHECK (currency ~ '^[A-Z]{3}$') NOT VALID;

ALTER TABLE learning.courses VALIDATE CONSTRAINT learning_courses_type_check;
ALTER TABLE learning.courses VALIDATE CONSTRAINT learning_courses_status_check;
ALTER TABLE learning.courses VALIDATE CONSTRAINT learning_courses_currency_check;

CREATE INDEX learning_courses_creator_updated_idx
    ON learning.courses (creator_id, updated_at DESC, id)
    WHERE deleted_at IS NULL;

-- +goose Down
DROP INDEX IF EXISTS learning.learning_courses_creator_updated_idx;

ALTER TABLE learning.courses
    DROP CONSTRAINT IF EXISTS learning_courses_currency_check,
    DROP CONSTRAINT IF EXISTS learning_courses_status_check,
    DROP CONSTRAINT IF EXISTS learning_courses_type_check;

DELETE FROM learning.course_translations
WHERE legacy_id IS NULL;

DELETE FROM learning.courses
WHERE legacy_id IS NULL;

ALTER TABLE learning.course_translations
    ALTER COLUMN legacy_id SET NOT NULL;

ALTER TABLE learning.courses
    ALTER COLUMN legacy_id SET NOT NULL;
