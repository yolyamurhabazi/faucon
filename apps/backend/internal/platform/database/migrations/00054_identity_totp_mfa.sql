-- +goose Up
CREATE TABLE identity.mfa_methods (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id uuid NOT NULL UNIQUE REFERENCES identity.accounts(id) ON DELETE CASCADE,
    method_type varchar(16) NOT NULL DEFAULT 'totp' CHECK (method_type = 'totp'),
    secret_ciphertext bytea NOT NULL,
    secret_nonce bytea NOT NULL,
    status varchar(16) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'active', 'disabled')),
    last_used_step bigint,
    confirmed_at timestamptz,
    disabled_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT mfa_methods_nonce_length CHECK (octet_length(secret_nonce) = 12),
    CONSTRAINT mfa_methods_ciphertext_not_empty CHECK (octet_length(secret_ciphertext) >= 32),
    CONSTRAINT mfa_methods_confirmation_consistent CHECK (
        (status = 'pending' AND confirmed_at IS NULL AND disabled_at IS NULL)
        OR (status = 'active' AND confirmed_at IS NOT NULL AND disabled_at IS NULL)
        OR (status = 'disabled' AND disabled_at IS NOT NULL)
    )
);
CREATE INDEX mfa_methods_active_account_idx ON identity.mfa_methods (account_id) WHERE status = 'active';

CREATE TABLE identity.mfa_recovery_codes (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    method_id uuid NOT NULL REFERENCES identity.mfa_methods(id) ON DELETE CASCADE,
    code_hash bytea NOT NULL,
    used_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT mfa_recovery_codes_hash_length CHECK (octet_length(code_hash) = 32),
    UNIQUE (method_id, code_hash)
);
CREATE INDEX mfa_recovery_codes_available_idx ON identity.mfa_recovery_codes (method_id) WHERE used_at IS NULL;

CREATE TABLE identity.mfa_login_challenges (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE CASCADE,
    method_id uuid NOT NULL REFERENCES identity.mfa_methods(id) ON DELETE CASCADE,
    auth_version integer NOT NULL CHECK (auth_version > 0),
    user_agent_hash bytea,
    ip_hash bytea,
    attempt_count smallint NOT NULL DEFAULT 0 CHECK (attempt_count BETWEEN 0 AND 5),
    expires_at timestamptz NOT NULL,
    consumed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT mfa_login_challenges_expiry CHECK (expires_at > created_at),
    CONSTRAINT mfa_login_challenges_user_agent_hash_length CHECK (user_agent_hash IS NULL OR octet_length(user_agent_hash) = 32),
    CONSTRAINT mfa_login_challenges_ip_hash_length CHECK (ip_hash IS NULL OR octet_length(ip_hash) = 32)
);
CREATE INDEX mfa_login_challenges_account_active_idx ON identity.mfa_login_challenges (account_id, expires_at DESC) WHERE consumed_at IS NULL;
CREATE INDEX mfa_login_challenges_expiry_idx ON identity.mfa_login_challenges (expires_at) WHERE consumed_at IS NULL;

REVOKE ALL ON identity.mfa_methods FROM PUBLIC;
REVOKE ALL ON identity.mfa_recovery_codes FROM PUBLIC;
REVOKE ALL ON identity.mfa_login_challenges FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS identity.mfa_login_challenges;
DROP TABLE IF EXISTS identity.mfa_recovery_codes;
DROP TABLE IF EXISTS identity.mfa_methods;
