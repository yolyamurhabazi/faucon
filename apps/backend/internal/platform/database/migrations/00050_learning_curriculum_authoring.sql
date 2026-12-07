-- +goose Up
ALTER TABLE learning.chapters ALTER COLUMN legacy_id DROP NOT NULL;
ALTER TABLE learning.chapter_translations ALTER COLUMN legacy_id DROP NOT NULL;
ALTER TABLE learning.chapter_items ALTER COLUMN legacy_id DROP NOT NULL;
ALTER TABLE learning.chapter_items ALTER COLUMN item_legacy_id DROP NOT NULL;
ALTER TABLE learning.text_lessons ALTER COLUMN legacy_id DROP NOT NULL;
ALTER TABLE learning.text_lesson_translations ALTER COLUMN legacy_id DROP NOT NULL;

ALTER TABLE learning.chapters
    ADD CONSTRAINT learning_chapters_status_valid
    CHECK (status IN ('active', 'inactive')) NOT VALID,
    ADD CONSTRAINT learning_chapters_display_order_valid
    CHECK (display_order >= 0) NOT VALID;
ALTER TABLE learning.chapters VALIDATE CONSTRAINT learning_chapters_status_valid;
ALTER TABLE learning.chapters VALIDATE CONSTRAINT learning_chapters_display_order_valid;

ALTER TABLE learning.chapter_items
    ADD CONSTRAINT learning_chapter_items_display_order_valid
    CHECK (display_order >= 0) NOT VALID;
ALTER TABLE learning.chapter_items VALIDATE CONSTRAINT learning_chapter_items_display_order_valid;

ALTER TABLE learning.text_lessons
    ADD CONSTRAINT learning_text_lessons_status_valid
    CHECK (status IN ('active', 'inactive')) NOT VALID;
ALTER TABLE learning.text_lessons VALIDATE CONSTRAINT learning_text_lessons_status_valid;

CREATE INDEX learning_text_lessons_active_idx
    ON learning.text_lessons (chapter_item_id) WHERE status = 'active';

-- +goose Down
DROP INDEX IF EXISTS learning.learning_text_lessons_active_idx;
ALTER TABLE learning.text_lessons DROP CONSTRAINT IF EXISTS learning_text_lessons_status_valid;
ALTER TABLE learning.chapter_items DROP CONSTRAINT IF EXISTS learning_chapter_items_display_order_valid;
ALTER TABLE learning.chapters DROP CONSTRAINT IF EXISTS learning_chapters_display_order_valid;
ALTER TABLE learning.chapters DROP CONSTRAINT IF EXISTS learning_chapters_status_valid;

DELETE FROM learning.text_lessons WHERE legacy_id IS NULL;
DELETE FROM learning.chapter_items WHERE legacy_id IS NULL;
DELETE FROM learning.chapters WHERE legacy_id IS NULL;

ALTER TABLE learning.text_lesson_translations ALTER COLUMN legacy_id SET NOT NULL;
ALTER TABLE learning.text_lessons ALTER COLUMN legacy_id SET NOT NULL;
ALTER TABLE learning.chapter_items ALTER COLUMN item_legacy_id SET NOT NULL;
ALTER TABLE learning.chapter_items ALTER COLUMN legacy_id SET NOT NULL;
ALTER TABLE learning.chapter_translations ALTER COLUMN legacy_id SET NOT NULL;
ALTER TABLE learning.chapters ALTER COLUMN legacy_id SET NOT NULL;
