-- +goose Up
ALTER TABLE learning.meeting_bookings
    ADD COLUMN access_configured_at timestamptz,
    ADD COLUMN finished_at timestamptz,
    ADD COLUMN finished_by uuid REFERENCES identity.accounts(id) ON DELETE RESTRICT;

UPDATE learning.meeting_bookings
SET access_configured_at = updated_at
WHERE access_details_encrypted IS NOT NULL;

UPDATE learning.meeting_bookings
SET finished_at = updated_at
WHERE status = 'finished';

CREATE INDEX learning_meeting_bookings_lifecycle_idx
    ON learning.meeting_bookings(status,starts_at,id)
    WHERE status IN ('pending','open');

COMMENT ON COLUMN learning.meeting_bookings.access_configured_at IS
    'Timestamp at which an instructor last configured encrypted online access details.';
COMMENT ON COLUMN learning.meeting_bookings.finished_by IS
    'Participant or instructor who explicitly closed the meeting.';

REVOKE ALL ON learning.meeting_bookings FROM PUBLIC;

-- +goose Down
DROP INDEX IF EXISTS learning.learning_meeting_bookings_lifecycle_idx;
ALTER TABLE learning.meeting_bookings
    DROP COLUMN IF EXISTS finished_by,
    DROP COLUMN IF EXISTS finished_at,
    DROP COLUMN IF EXISTS access_configured_at;
