-- +goose Up
CREATE TABLE identity.account_consents (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE CASCADE,
    consent_type varchar(32) NOT NULL,
    policy_version varchar(64) NOT NULL,
    source varchar(32) NOT NULL DEFAULT 'web_registration',
    ip_hash bytea,
    accepted_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    revoked_at timestamptz,
    CONSTRAINT account_consents_type_valid
        CHECK (consent_type IN ('terms', 'privacy')),
    CONSTRAINT account_consents_policy_not_blank
        CHECK (btrim(policy_version) <> ''),
    CONSTRAINT account_consents_source_not_blank
        CHECK (btrim(source) <> ''),
    CONSTRAINT account_consents_ip_hash_length
        CHECK (ip_hash IS NULL OR octet_length(ip_hash) = 32),
    UNIQUE (account_id, consent_type, policy_version)
);

CREATE INDEX account_consents_account_time_idx
    ON identity.account_consents (account_id, accepted_at DESC);

REVOKE ALL ON identity.account_consents FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS identity.account_consents;
