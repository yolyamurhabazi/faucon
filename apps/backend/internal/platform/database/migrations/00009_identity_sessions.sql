-- +goose Up
CREATE TABLE identity.sessions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE CASCADE,
    token_hash bytea NOT NULL UNIQUE,
    csrf_hash bytea NOT NULL,
    auth_version integer NOT NULL CHECK (auth_version > 0),
    user_agent_hash bytea,
    ip_hash bytea,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_seen_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz,
    CONSTRAINT sessions_token_hash_length CHECK (octet_length(token_hash) = 32),
    CONSTRAINT sessions_csrf_hash_length CHECK (octet_length(csrf_hash) = 32),
    CONSTRAINT sessions_user_agent_hash_length CHECK (user_agent_hash IS NULL OR octet_length(user_agent_hash) = 32),
    CONSTRAINT sessions_ip_hash_length CHECK (ip_hash IS NULL OR octet_length(ip_hash) = 32),
    CONSTRAINT sessions_expiry_after_creation CHECK (expires_at > created_at)
);

CREATE INDEX sessions_account_active_idx
    ON identity.sessions (account_id, expires_at DESC)
    WHERE revoked_at IS NULL;
CREATE INDEX sessions_expiry_idx
    ON identity.sessions (expires_at) WHERE revoked_at IS NULL;

CREATE TABLE identity.authentication_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    event_type varchar(32) NOT NULL,
    success boolean NOT NULL,
    reason varchar(64),
    identifier_hash bytea,
    ip_hash bytea,
    session_id uuid REFERENCES identity.sessions(id) ON DELETE SET NULL,
    occurred_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT authentication_events_type_valid CHECK (
        event_type IN ('login', 'logout', 'logout_all', 'session_rejected')
    ),
    CONSTRAINT authentication_events_identifier_hash_length CHECK (
        identifier_hash IS NULL OR octet_length(identifier_hash) = 32
    ),
    CONSTRAINT authentication_events_ip_hash_length CHECK (
        ip_hash IS NULL OR octet_length(ip_hash) = 32
    )
);

CREATE INDEX authentication_events_account_time_idx
    ON identity.authentication_events (account_id, occurred_at DESC);
CREATE INDEX authentication_events_time_idx
    ON identity.authentication_events (occurred_at DESC);

REVOKE ALL ON identity.sessions FROM PUBLIC;
REVOKE ALL ON identity.authentication_events FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS identity.authentication_events;
DROP TABLE IF EXISTS identity.sessions;
