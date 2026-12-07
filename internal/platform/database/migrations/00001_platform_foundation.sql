-- +goose Up
CREATE SCHEMA IF NOT EXISTS platform;

COMMENT ON SCHEMA platform IS
    'Cross-domain infrastructure owned by the Learn-to-Impact platform.';

CREATE TABLE platform.outbox_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    aggregate_type text NOT NULL,
    aggregate_id text NOT NULL,
    event_type text NOT NULL,
    payload jsonb NOT NULL,
    metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
    occurred_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    published_at timestamptz,
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    next_attempt_at timestamptz,
    last_error text,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT outbox_events_payload_is_object
        CHECK (jsonb_typeof(payload) = 'object'),
    CONSTRAINT outbox_events_metadata_is_object
        CHECK (jsonb_typeof(metadata) = 'object')
);

CREATE INDEX outbox_events_unpublished_idx
    ON platform.outbox_events (occurred_at, id)
    WHERE published_at IS NULL;

CREATE INDEX outbox_events_retry_idx
    ON platform.outbox_events (next_attempt_at, id)
    WHERE published_at IS NULL AND next_attempt_at IS NOT NULL;

CREATE TABLE platform.idempotency_keys (
    scope text NOT NULL,
    idempotency_key text NOT NULL,
    request_hash char(64) NOT NULL,
    owner_public_id uuid,
    response_status integer,
    response_body jsonb,
    locked_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    completed_at timestamptz,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (scope, idempotency_key),
    CONSTRAINT idempotency_key_not_blank CHECK (btrim(idempotency_key) <> ''),
    CONSTRAINT idempotency_response_status_valid
        CHECK (response_status IS NULL OR response_status BETWEEN 100 AND 599),
    CONSTRAINT idempotency_completion_consistent
        CHECK (
            (completed_at IS NULL AND response_status IS NULL)
            OR (completed_at IS NOT NULL AND response_status IS NOT NULL)
        )
);

CREATE INDEX idempotency_keys_expiry_idx
    ON platform.idempotency_keys (expires_at);

CREATE TABLE platform.audit_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    actor_public_id uuid,
    actor_type text NOT NULL DEFAULT 'user',
    action text NOT NULL,
    resource_type text NOT NULL,
    resource_public_id text,
    correlation_id text,
    request_id text,
    ip_address inet,
    user_agent text,
    changes jsonb NOT NULL DEFAULT '{}'::jsonb,
    context jsonb NOT NULL DEFAULT '{}'::jsonb,
    occurred_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT audit_events_changes_is_object
        CHECK (jsonb_typeof(changes) = 'object'),
    CONSTRAINT audit_events_context_is_object
        CHECK (jsonb_typeof(context) = 'object')
);

CREATE INDEX audit_events_resource_idx
    ON platform.audit_events (resource_type, resource_public_id, occurred_at DESC);

CREATE INDEX audit_events_actor_idx
    ON platform.audit_events (actor_public_id, occurred_at DESC)
    WHERE actor_public_id IS NOT NULL;

-- +goose Down
DROP TABLE IF EXISTS platform.audit_events;
DROP TABLE IF EXISTS platform.idempotency_keys;
DROP TABLE IF EXISTS platform.outbox_events;
DROP SCHEMA IF EXISTS platform;
