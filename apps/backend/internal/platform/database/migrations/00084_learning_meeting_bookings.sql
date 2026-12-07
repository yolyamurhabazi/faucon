-- +goose Up
CREATE TABLE learning.meeting_bookings (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    meeting_time_id uuid NOT NULL REFERENCES learning.instructor_meeting_times(id) ON DELETE RESTRICT,
    learner_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    sale_id uuid REFERENCES commerce.sales(id) ON DELETE RESTRICT,
    booking_date date NOT NULL,
    starts_at timestamptz NOT NULL,
    ends_at timestamptz NOT NULL,
    currency char(3) NOT NULL,
    paid_amount_minor bigint NOT NULL DEFAULT 0 CHECK (paid_amount_minor >= 0),
    meeting_type varchar(16) NOT NULL CHECK (meeting_type IN ('in_person','online')),
    participant_count integer NOT NULL DEFAULT 1 CHECK (participant_count > 0),
    discount_percent integer CHECK (discount_percent IS NULL OR discount_percent BETWEEN 0 AND 100),
    description text,
    status varchar(16) NOT NULL CHECK (status IN ('pending','open','finished','canceled')),
    access_details_encrypted bytea,
    access_details_digest char(64),
    locked_at timestamptz,
    reserved_at timestamptz,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT learning_meeting_booking_period CHECK (starts_at < ends_at),
    CONSTRAINT learning_meeting_booking_currency_upper CHECK (currency = upper(currency)),
    CONSTRAINT learning_meeting_booking_access_pair CHECK (
        (access_details_encrypted IS NULL AND access_details_digest IS NULL)
        OR (access_details_encrypted IS NOT NULL AND access_details_digest IS NOT NULL)
    )
);

CREATE UNIQUE INDEX learning_meeting_bookings_active_slot_unique_idx
    ON learning.meeting_bookings(meeting_time_id,booking_date)
    WHERE status IN ('pending','open');

CREATE INDEX learning_meeting_bookings_learner_idx
    ON learning.meeting_bookings(learner_id,status,starts_at DESC,id DESC);

CREATE INDEX learning_meeting_bookings_instructor_idx
    ON learning.meeting_bookings(meeting_time_id,status,starts_at DESC,id DESC);

CREATE INDEX learning_meeting_bookings_sale_idx
    ON learning.meeting_bookings(sale_id,id)
    WHERE sale_id IS NOT NULL;

COMMENT ON TABLE learning.meeting_bookings IS
    'Instructor meeting reservations. Session access details are authenticated ciphertext and are never stored in plaintext.';
COMMENT ON COLUMN learning.meeting_bookings.access_details_encrypted IS
    'AES-GCM payload containing access link and password. The booking UUID is authenticated as associated data.';

REVOKE ALL ON learning.meeting_bookings FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS learning.meeting_bookings;
