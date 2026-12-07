-- +goose Up
CREATE SCHEMA IF NOT EXISTS archive;

CREATE TABLE archive.user_login_histories (
    public_id uuid PRIMARY KEY,
    legacy_id bigint NOT NULL UNIQUE,
    source_run_id uuid NOT NULL,
    account_id uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    browser varchar(120),
    device varchar(120),
    operating_system varchar(160),
    ip_hash bytea,
    country varchar(120),
    city varchar(120),
    session_key_hash bytea NOT NULL,
    session_started_at timestamptz,
    session_ended_at timestamptz,
    end_session_type varchar(24),
    source_created_at timestamptz NOT NULL,
    archived_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT archive_login_history_ip_hash_length CHECK (ip_hash IS NULL OR octet_length(ip_hash) = 32),
    CONSTRAINT archive_login_history_session_hash_length CHECK (octet_length(session_key_hash) = 32),
    CONSTRAINT archive_login_history_end_type_valid CHECK (end_session_type IS NULL OR end_session_type IN ('default','by_admin','by_user'))
);

CREATE INDEX archive_login_history_account_time_idx
    ON archive.user_login_histories (account_id, session_started_at DESC);
CREATE INDEX archive_login_history_started_idx
    ON archive.user_login_histories (session_started_at DESC);

INSERT INTO archive.user_login_histories (
    public_id, legacy_id, source_run_id, account_id, browser, device,
    operating_system, ip_hash, country, city, session_key_hash,
    session_started_at, session_ended_at, end_session_type, source_created_at
)
SELECT
    md5('legacy-user-login-history:' || (source.payload->>'id'))::uuid,
    (source.payload->>'id')::bigint,
    source.run_id,
    account.id,
    NULLIF(btrim(source.payload->>'browser'), ''),
    NULLIF(btrim(source.payload->>'device'), ''),
    NULLIF(btrim(source.payload->>'os'), ''),
    CASE WHEN NULLIF(btrim(source.payload->>'ip'), '') IS NULL THEN NULL
         ELSE sha256(convert_to(source.payload->>'ip', 'UTF8')) END,
    NULLIF(btrim(source.payload->>'country'), ''),
    NULLIF(btrim(source.payload->>'city'), ''),
    sha256(convert_to(COALESCE(source.payload->>'session_id', ''), 'UTF8')),
    CASE WHEN NULLIF(source.payload->>'session_start_at', '') IS NULL THEN NULL
         ELSE to_timestamp((source.payload->>'session_start_at')::double precision) END,
    CASE WHEN NULLIF(source.payload->>'session_end_at', '') IS NULL THEN NULL
         ELSE to_timestamp((source.payload->>'session_end_at')::double precision) END,
    NULLIF(source.payload->>'end_session_type', ''),
    to_timestamp((source.payload->>'created_at')::double precision)
FROM migration.active_source_rows source
JOIN identity.accounts account ON account.legacy_id = (source.payload->>'user_id')::bigint
WHERE source.table_name = 'user_login_histories';

COMMENT ON TABLE archive.user_login_histories IS 'Immutable, privacy-reduced copy of legacy login history. Raw session identifiers and IP addresses are never retained.';
REVOKE ALL ON archive.user_login_histories FROM PUBLIC;

-- Native sessions now remain available as a security history after revocation
-- or expiry. Retention will be enforced by the maintenance worker rather than
-- deleting records whenever the account logs in again.

-- +goose Down
DROP TABLE IF EXISTS archive.user_login_histories;
