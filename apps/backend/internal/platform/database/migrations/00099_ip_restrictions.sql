-- +goose Up
CREATE SEQUENCE identity.native_ip_restriction_legacy_id_seq
    AS bigint INCREMENT BY -1 START WITH -1 MINVALUE -9223372036854775807 MAXVALUE -1;

CREATE TABLE identity.ip_restrictions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE DEFAULT nextval('identity.native_ip_restriction_legacy_id_seq'),
    type varchar(16) NOT NULL CHECK (type IN ('full_ip','ip_range','country')),
    value varchar(255) NOT NULL,
    exact_ip inet,
    ip_network cidr,
    country_code char(2),
    reason varchar(1000) NOT NULL,
    active boolean NOT NULL DEFAULT true,
    administration_version bigint NOT NULL DEFAULT 1 CHECK (administration_version > 0),
    created_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT ip_restrictions_value_not_blank CHECK (btrim(value) <> ''),
    CONSTRAINT ip_restrictions_reason_not_blank CHECK (btrim(reason) <> ''),
    CONSTRAINT ip_restrictions_value_matches_type CHECK (
        (type='full_ip' AND exact_ip IS NOT NULL AND ip_network IS NULL AND country_code IS NULL)
        OR (type='ip_range' AND exact_ip IS NULL AND ip_network IS NOT NULL AND country_code IS NULL)
        OR (type='country' AND exact_ip IS NULL AND ip_network IS NULL AND country_code IS NOT NULL)
    ),
    CONSTRAINT ip_restrictions_country_uppercase CHECK (country_code IS NULL OR country_code = upper(country_code))
);

CREATE UNIQUE INDEX ip_restrictions_exact_ip_unique
    ON identity.ip_restrictions (exact_ip) WHERE type='full_ip';
CREATE UNIQUE INDEX ip_restrictions_network_unique
    ON identity.ip_restrictions (ip_network) WHERE type='ip_range';
CREATE UNIQUE INDEX ip_restrictions_country_unique
    ON identity.ip_restrictions (country_code) WHERE type='country';
CREATE INDEX ip_restrictions_active_type_idx
    ON identity.ip_restrictions (active, type, created_at DESC);

COMMENT ON TABLE identity.ip_restrictions IS 'Versioned deny rules evaluated with OR semantics against a trusted client-address resolver.';

-- The active extraction contains no legacy restriction. Refuse to silently
-- ignore future source rows until their wildcard/country values are reviewed.
-- +goose StatementBegin
DO $$
DECLARE source_count bigint;
BEGIN
    SELECT count(*) INTO source_count
    FROM migration.active_source_rows
    WHERE table_name = 'ip_restrictions';
    IF source_count <> 0 THEN
        RAISE EXCEPTION 'migration 99 expects 0 legacy ip_restrictions rows, found %', source_count;
    END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE IF EXISTS identity.ip_restrictions;
DROP SEQUENCE IF EXISTS identity.native_ip_restriction_legacy_id_seq;
