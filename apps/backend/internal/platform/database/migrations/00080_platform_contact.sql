-- +goose Up
CREATE TABLE platform.contact_settings (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    phone_numbers text[] NOT NULL DEFAULT '{}',
    email_addresses text[] NOT NULL DEFAULT '{}',
    address text,
    latitude numeric(9,6),
    longitude numeric(9,6),
    map_zoom smallint NOT NULL DEFAULT 12 CHECK (map_zoom BETWEEN 1 AND 20),
    additional_title text,
    additional_body text,
    additional_image text,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT platform_contact_coordinates_complete CHECK (
        (latitude IS NULL AND longitude IS NULL)
        OR (latitude BETWEEN -90 AND 90 AND longitude BETWEEN -180 AND 180)
    )
);

INSERT INTO platform.contact_settings (singleton) VALUES (true);

CREATE TABLE platform.contact_messages (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    account_id uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    request_id uuid NOT NULL UNIQUE,
    request_hash char(64) NOT NULL CHECK (request_hash ~ '^[0-9a-f]{64}$'),
    name text NOT NULL CHECK (char_length(btrim(name)) BETWEEN 2 AND 120),
    email text NOT NULL CHECK (char_length(email) BETWEEN 3 AND 254),
    phone text NOT NULL CHECK (char_length(btrim(phone)) BETWEEN 5 AND 40),
    subject text NOT NULL CHECK (char_length(btrim(subject)) BETWEEN 3 AND 200),
    message text NOT NULL CHECK (char_length(btrim(message)) BETWEEN 10 AND 10000),
    status varchar(20) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','replied','closed','spam')),
    reply text,
    submitted_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    replied_at timestamptz,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT platform_contact_reply_consistent CHECK (
        (status <> 'replied') OR (reply IS NOT NULL AND btrim(reply) <> '' AND replied_at IS NOT NULL)
    )
);

CREATE INDEX platform_contact_messages_queue_idx
    ON platform.contact_messages (status, submitted_at, id);
CREATE INDEX platform_contact_messages_account_idx
    ON platform.contact_messages (account_id, submitted_at DESC, id DESC)
    WHERE account_id IS NOT NULL;
CREATE INDEX platform_contact_messages_email_idx
    ON platform.contact_messages (lower(email), submitted_at DESC);

COMMENT ON TABLE platform.contact_messages IS
    'Public contact submissions. Personal contents remain in PostgreSQL and are never copied into the event stream.';

-- +goose Down
DROP TABLE IF EXISTS platform.contact_messages;
DROP TABLE IF EXISTS platform.contact_settings;
