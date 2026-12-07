-- +goose Up
CREATE TABLE identity.challenges (
    id uuid PRIMARY KEY,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE CASCADE,
    purpose varchar(32) NOT NULL,
    destination_hash bytea NOT NULL,
    code_hash bytea NOT NULL,
    link_token_hash bytea NOT NULL,
    encrypted_delivery bytea NOT NULL,
    attempts_remaining smallint NOT NULL DEFAULT 6 CHECK (attempts_remaining BETWEEN 0 AND 6),
    resend_available_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL,
    consumed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT challenges_purpose_valid CHECK (purpose IN ('email_verification', 'password_reset')),
    CONSTRAINT challenges_destination_hash_length CHECK (octet_length(destination_hash) = 32),
    CONSTRAINT challenges_code_hash_length CHECK (octet_length(code_hash) = 32),
    CONSTRAINT challenges_link_hash_length CHECK (octet_length(link_token_hash) = 32),
    CONSTRAINT challenges_delivery_not_empty CHECK (octet_length(encrypted_delivery) > 28),
    CONSTRAINT challenges_expiry_after_creation CHECK (expires_at > created_at),
    CONSTRAINT challenges_resend_before_expiry CHECK (resend_available_at < expires_at)
);

CREATE INDEX challenges_account_purpose_active_idx
    ON identity.challenges (account_id, purpose, created_at DESC)
    WHERE consumed_at IS NULL;
CREATE INDEX challenges_expiry_idx
    ON identity.challenges (expires_at) WHERE consumed_at IS NULL;

REVOKE ALL ON identity.challenges FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS identity.challenges;
