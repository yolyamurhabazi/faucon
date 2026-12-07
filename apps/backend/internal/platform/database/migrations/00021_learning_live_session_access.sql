-- +goose Up
CREATE TABLE learning.live_session_access (
    chapter_item_id uuid PRIMARY KEY REFERENCES learning.live_sessions(chapter_item_id) ON DELETE CASCADE,
    legacy_id bigint UNIQUE,
    join_url text,
    join_before_minutes integer NOT NULL DEFAULT 15 CHECK (join_before_minutes BETWEEN 0 AND 240),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK (join_url IS NULL OR join_url ~* '^https?://')
);

CREATE TABLE learning.live_session_attendance (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    session_item_id uuid NOT NULL REFERENCES learning.live_sessions(chapter_item_id) ON DELETE CASCADE,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE CASCADE,
    status varchar(16) NOT NULL DEFAULT 'present',
    source_kind varchar(16) NOT NULL DEFAULT 'join',
    joined_at timestamptz NOT NULL,
    edited_at timestamptz,
    UNIQUE (session_item_id, account_id),
    CHECK (status IN ('present', 'late', 'absent')),
    CHECK (source_kind IN ('join', 'provider', 'manual', 'imported'))
);

CREATE INDEX learning_live_session_attendance_account_idx
    ON learning.live_session_attendance (account_id, joined_at DESC);

COMMENT ON TABLE learning.live_session_access IS
    'Restricted live-session destinations. Join URLs are released only after server-side authorization and time-window checks.';
COMMENT ON TABLE learning.live_session_attendance IS
    'Deduplicated attendance evidence. A join click is evidence of access, not proof of full participation.';

REVOKE ALL ON learning.live_session_access FROM PUBLIC;
REVOKE ALL ON learning.live_session_attendance FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS learning.live_session_attendance;
DROP TABLE IF EXISTS learning.live_session_access;
