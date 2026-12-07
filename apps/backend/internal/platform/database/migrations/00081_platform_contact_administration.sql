-- +goose Up
ALTER TABLE platform.contact_messages
    ADD COLUMN reply_request_id uuid UNIQUE,
    ADD COLUMN reply_request_hash char(64),
    ADD COLUMN reply_requested_at timestamptz,
    ADD COLUMN reply_delivery_status varchar(20) NOT NULL DEFAULT 'not_requested',
    ADD COLUMN reply_delivery_attempts integer NOT NULL DEFAULT 0,
    ADD COLUMN reply_delivery_next_attempt_at timestamptz,
    ADD COLUMN reply_delivery_locked_by text,
    ADD COLUMN reply_delivery_locked_at timestamptz,
    ADD COLUMN reply_delivery_error text,
    ADD COLUMN reply_delivered_at timestamptz,
    ADD COLUMN delete_request_id uuid UNIQUE,
    ADD COLUMN deleted_at timestamptz,
    ADD CONSTRAINT platform_contact_reply_request_hash_valid CHECK (
        reply_request_hash IS NULL OR reply_request_hash ~ '^[0-9a-f]{64}$'
    ),
    ADD CONSTRAINT platform_contact_reply_delivery_status_valid CHECK (
        reply_delivery_status IN ('not_requested','pending','processing','sent','failed')
    ),
    ADD CONSTRAINT platform_contact_reply_delivery_attempts_valid CHECK (
        reply_delivery_attempts BETWEEN 0 AND 20
    ),
    ADD CONSTRAINT platform_contact_reply_request_consistent CHECK (
        (reply_request_id IS NULL AND reply_request_hash IS NULL AND reply_requested_at IS NULL)
        OR (reply_request_id IS NOT NULL AND reply_request_hash IS NOT NULL AND reply_requested_at IS NOT NULL)
    );

UPDATE platform.contact_messages
SET reply_delivery_status = 'sent',
    reply_delivered_at = COALESCE(replied_at, updated_at)
WHERE status = 'replied' AND reply IS NOT NULL;

CREATE INDEX platform_contact_messages_admin_queue_idx
    ON platform.contact_messages (status, submitted_at DESC, id DESC)
    WHERE deleted_at IS NULL;

CREATE INDEX platform_contact_messages_reply_delivery_idx
    ON platform.contact_messages (reply_delivery_status, reply_delivery_next_attempt_at, reply_requested_at, id)
    WHERE deleted_at IS NULL AND reply_delivery_status IN ('pending','failed');

-- +goose Down
DROP INDEX IF EXISTS platform.platform_contact_messages_reply_delivery_idx;
DROP INDEX IF EXISTS platform.platform_contact_messages_admin_queue_idx;
ALTER TABLE platform.contact_messages
    DROP CONSTRAINT IF EXISTS platform_contact_reply_request_consistent,
    DROP CONSTRAINT IF EXISTS platform_contact_reply_delivery_attempts_valid,
    DROP CONSTRAINT IF EXISTS platform_contact_reply_delivery_status_valid,
    DROP CONSTRAINT IF EXISTS platform_contact_reply_request_hash_valid,
    DROP COLUMN IF EXISTS deleted_at,
    DROP COLUMN IF EXISTS delete_request_id,
    DROP COLUMN IF EXISTS reply_delivered_at,
    DROP COLUMN IF EXISTS reply_delivery_error,
    DROP COLUMN IF EXISTS reply_delivery_locked_at,
    DROP COLUMN IF EXISTS reply_delivery_locked_by,
    DROP COLUMN IF EXISTS reply_delivery_next_attempt_at,
    DROP COLUMN IF EXISTS reply_delivery_attempts,
    DROP COLUMN IF EXISTS reply_delivery_status,
    DROP COLUMN IF EXISTS reply_requested_at,
    DROP COLUMN IF EXISTS reply_request_hash,
    DROP COLUMN IF EXISTS reply_request_id;
