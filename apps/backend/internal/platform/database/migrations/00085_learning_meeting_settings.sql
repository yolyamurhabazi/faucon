-- +goose Up
ALTER TABLE learning.instructor_meetings
    ADD COLUMN updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP;

ALTER TABLE learning.instructor_meeting_times
    ADD COLUMN updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP;

CREATE UNIQUE INDEX learning_instructor_meetings_creator_unique
    ON learning.instructor_meetings(creator_id);

CREATE UNIQUE INDEX learning_instructor_meeting_times_exact_slot_unique
    ON learning.instructor_meeting_times(meeting_id,day_label,meeting_type,starts_at,ends_at)
    WHERE starts_at IS NOT NULL AND ends_at IS NOT NULL;

REVOKE ALL ON learning.instructor_meetings FROM PUBLIC;
REVOKE ALL ON learning.instructor_meeting_times FROM PUBLIC;

-- +goose Down
DROP INDEX IF EXISTS learning.learning_instructor_meeting_times_exact_slot_unique;
DROP INDEX IF EXISTS learning.learning_instructor_meetings_creator_unique;
ALTER TABLE learning.instructor_meeting_times DROP COLUMN IF EXISTS updated_at;
ALTER TABLE learning.instructor_meetings DROP COLUMN IF EXISTS updated_at;
