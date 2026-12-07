-- +goose Up
CREATE SCHEMA IF NOT EXISTS migration;

COMMENT ON SCHEMA migration IS
    'Private staging area for repeatable source snapshots, reconciliation and delta replay.';

CREATE TABLE migration.runs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    source text NOT NULL,
    source_database text NOT NULL,
    manifest_sha256 char(64) NOT NULL UNIQUE,
    catalog_sha256 char(64) NOT NULL,
    generated_at timestamptz NOT NULL,
    status varchar(20) NOT NULL DEFAULT 'loading'
        CHECK (status IN ('loading', 'loaded', 'failed', 'reconciling', 'reconciled')),
    expected_tables integer NOT NULL CHECK (expected_tables >= 0),
    expected_rows bigint NOT NULL CHECK (expected_rows >= 0),
    loaded_tables integer NOT NULL DEFAULT 0 CHECK (loaded_tables >= 0),
    loaded_rows bigint NOT NULL DEFAULT 0 CHECK (loaded_rows >= 0),
    metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
    started_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    completed_at timestamptz,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT migration_runs_metadata_is_object CHECK (jsonb_typeof(metadata) = 'object')
);

CREATE TABLE migration.source_tables (
    run_id uuid NOT NULL REFERENCES migration.runs(id) ON DELETE CASCADE,
    table_name text NOT NULL,
    domain text NOT NULL,
    disposition text NOT NULL,
    target_schema text NOT NULL,
    key_strategy text NOT NULL,
    expected_rows bigint NOT NULL CHECK (expected_rows >= 0),
    loaded_rows bigint NOT NULL DEFAULT 0 CHECK (loaded_rows >= 0),
    status varchar(20) NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'loading', 'loaded', 'failed', 'quarantined')),
    error_message text,
    loaded_at timestamptz,
    PRIMARY KEY (run_id, table_name)
);

CREATE INDEX migration_source_tables_domain_idx
    ON migration.source_tables (run_id, domain, status);

CREATE TABLE migration.source_batches (
    run_id uuid NOT NULL,
    table_name text NOT NULL,
    batch_number integer NOT NULL CHECK (batch_number > 0),
    relative_path text NOT NULL,
    checksum_sha256 char(64) NOT NULL,
    expected_rows integer NOT NULL CHECK (expected_rows >= 0),
    loaded_rows integer NOT NULL DEFAULT 0 CHECK (loaded_rows >= 0),
    status varchar(20) NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'loading', 'loaded', 'failed', 'quarantined')),
    error_message text,
    loaded_at timestamptz,
    PRIMARY KEY (run_id, table_name, batch_number),
    FOREIGN KEY (run_id, table_name)
        REFERENCES migration.source_tables(run_id, table_name) ON DELETE CASCADE
);

CREATE TABLE migration.source_rows (
    run_id uuid NOT NULL,
    table_name text NOT NULL,
    batch_number integer NOT NULL,
    row_number integer NOT NULL CHECK (row_number > 0),
    payload jsonb NOT NULL,
    payload_sha256 char(64) NOT NULL,
    loaded_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (run_id, table_name, batch_number, row_number),
    FOREIGN KEY (run_id, table_name, batch_number)
        REFERENCES migration.source_batches(run_id, table_name, batch_number) ON DELETE CASCADE,
    CONSTRAINT migration_source_rows_payload_is_object CHECK (jsonb_typeof(payload) = 'object')
);

CREATE INDEX migration_source_rows_table_idx
    ON migration.source_rows (run_id, table_name, row_number);

CREATE TABLE migration.id_map (
    run_id uuid NOT NULL REFERENCES migration.runs(id) ON DELETE CASCADE,
    domain text NOT NULL,
    source_table text NOT NULL,
    source_key text NOT NULL,
    target_schema text NOT NULL,
    target_table text NOT NULL,
    target_id uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (run_id, source_table, source_key),
    UNIQUE (run_id, target_schema, target_table, target_id)
);

CREATE TABLE migration.reconciliation_results (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id uuid NOT NULL REFERENCES migration.runs(id) ON DELETE CASCADE,
    domain text NOT NULL,
    check_name text NOT NULL,
    source_table text,
    target_table text,
    expected_value jsonb NOT NULL,
    actual_value jsonb NOT NULL,
    passed boolean NOT NULL,
    details jsonb NOT NULL DEFAULT '{}'::jsonb,
    checked_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT reconciliation_expected_is_object CHECK (jsonb_typeof(expected_value) = 'object'),
    CONSTRAINT reconciliation_actual_is_object CHECK (jsonb_typeof(actual_value) = 'object'),
    CONSTRAINT reconciliation_details_is_object CHECK (jsonb_typeof(details) = 'object')
);

CREATE INDEX reconciliation_results_run_passed_idx
    ON migration.reconciliation_results (run_id, passed, domain);

CREATE TABLE migration.quarantine_rows (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id uuid NOT NULL REFERENCES migration.runs(id) ON DELETE CASCADE,
    table_name text NOT NULL,
    batch_number integer,
    row_number integer,
    reason_code text NOT NULL,
    reason text NOT NULL,
    payload jsonb,
    quarantined_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    resolved_at timestamptz,
    CONSTRAINT quarantine_payload_is_object CHECK (payload IS NULL OR jsonb_typeof(payload) = 'object')
);

CREATE INDEX quarantine_rows_open_idx
    ON migration.quarantine_rows (run_id, table_name, quarantined_at)
    WHERE resolved_at IS NULL;

CREATE TABLE migration.delta_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    source_position text NOT NULL UNIQUE,
    table_name text NOT NULL,
    operation varchar(12) NOT NULL CHECK (operation IN ('insert', 'update', 'delete')),
    source_key jsonb NOT NULL,
    payload jsonb,
    event_sha256 char(64) NOT NULL UNIQUE,
    captured_at timestamptz NOT NULL,
    applied_at timestamptz,
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    last_error text,
    CONSTRAINT delta_source_key_is_object CHECK (jsonb_typeof(source_key) = 'object'),
    CONSTRAINT delta_payload_is_object CHECK (payload IS NULL OR jsonb_typeof(payload) = 'object')
);

CREATE INDEX delta_events_pending_idx
    ON migration.delta_events (captured_at, id) WHERE applied_at IS NULL;

REVOKE ALL ON SCHEMA migration FROM PUBLIC;
REVOKE ALL ON ALL TABLES IN SCHEMA migration FROM PUBLIC;

-- +goose Down
DROP SCHEMA IF EXISTS migration CASCADE;
