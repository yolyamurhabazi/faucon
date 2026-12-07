-- +goose Up
CREATE TABLE learning.instructor_meetings (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    creator_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE CASCADE,
    currency char(3) NOT NULL,
    online_amount_minor bigint CHECK (online_amount_minor IS NULL OR online_amount_minor >= 0),
    discount_percent integer CHECK (discount_percent IS NULL OR discount_percent BETWEEN 0 AND 100),
    in_person boolean NOT NULL DEFAULT false,
    in_person_amount_minor bigint CHECK (in_person_amount_minor IS NULL OR in_person_amount_minor >= 0),
    group_meeting boolean NOT NULL DEFAULT false,
    online_group_min_students integer CHECK (online_group_min_students IS NULL OR online_group_min_students > 0),
    online_group_max_students integer CHECK (online_group_max_students IS NULL OR online_group_max_students > 0),
    online_group_amount_minor bigint CHECK (online_group_amount_minor IS NULL OR online_group_amount_minor >= 0),
    in_person_group_min_students integer CHECK (in_person_group_min_students IS NULL OR in_person_group_min_students > 0),
    in_person_group_max_students integer CHECK (in_person_group_max_students IS NULL OR in_person_group_max_students > 0),
    in_person_group_amount_minor bigint CHECK (in_person_group_amount_minor IS NULL OR in_person_group_amount_minor >= 0),
    packages_enabled boolean NOT NULL DEFAULT false,
    disabled boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL,
    CONSTRAINT learning_instructor_meeting_online_group_range CHECK (
        online_group_min_students IS NULL OR online_group_max_students IS NULL OR online_group_min_students <= online_group_max_students
    ),
    CONSTRAINT learning_instructor_meeting_in_person_group_range CHECK (
        in_person_group_min_students IS NULL OR in_person_group_max_students IS NULL OR in_person_group_min_students <= in_person_group_max_students
    )
);

CREATE INDEX learning_instructor_meetings_creator_idx
    ON learning.instructor_meetings(creator_id,disabled,created_at DESC);

CREATE TABLE learning.instructor_meeting_times (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    meeting_id uuid NOT NULL REFERENCES learning.instructor_meetings(id) ON DELETE CASCADE,
    meeting_type varchar(16) NOT NULL DEFAULT 'all' CHECK (meeting_type IN ('all','in_person','online')),
    day_label varchar(16) NOT NULL CHECK (day_label IN ('saturday','sunday','monday','tuesday','wednesday','thursday','friday')),
    time_label varchar(64) NOT NULL CHECK (btrim(time_label) <> ''),
    starts_at time,
    ends_at time,
    description text,
    created_at timestamptz NOT NULL,
    CONSTRAINT learning_instructor_meeting_time_range CHECK (starts_at IS NULL OR ends_at IS NULL OR starts_at < ends_at)
);

CREATE INDEX learning_instructor_meeting_times_search_idx
    ON learning.instructor_meeting_times(meeting_id,day_label,meeting_type,starts_at,ends_at);

COMMENT ON TABLE learning.instructor_meetings IS
    'Native PostgreSQL availability and price configuration imported from legacy meetings.';
COMMENT ON TABLE learning.instructor_meeting_times IS
    'Weekly instructor availability. The original label is preserved even when a legacy time range cannot be parsed.';

-- +goose Down
DROP TABLE IF EXISTS learning.instructor_meeting_times;
DROP TABLE IF EXISTS learning.instructor_meetings;
