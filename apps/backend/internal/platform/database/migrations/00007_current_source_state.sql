-- +goose Up
CREATE TABLE migration.current_rows (
    run_id uuid NOT NULL,
    table_name text NOT NULL,
    source_key_sha256 char(64) NOT NULL,
    source_key jsonb NOT NULL,
    payload jsonb NOT NULL,
    source_position text NOT NULL,
    source_event_sha256 char(64),
    changed_at timestamptz NOT NULL,
    deleted_at timestamptz,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (run_id, table_name, source_key_sha256),
    FOREIGN KEY (run_id, table_name)
        REFERENCES migration.source_tables(run_id, table_name) ON DELETE CASCADE,
    CONSTRAINT current_rows_source_key_is_object CHECK (jsonb_typeof(source_key) = 'object'),
    CONSTRAINT current_rows_payload_is_object CHECK (jsonb_typeof(payload) = 'object')
);

CREATE INDEX current_rows_active_table_idx
    ON migration.current_rows (run_id, table_name, source_key_sha256)
    WHERE deleted_at IS NULL;
CREATE INDEX current_rows_source_key_gin_idx
    ON migration.current_rows USING gin (source_key jsonb_path_ops);

CREATE TABLE migration.delta_apply_failures (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id uuid NOT NULL REFERENCES migration.runs(id) ON DELETE CASCADE,
    delta_event_id uuid REFERENCES migration.delta_events(id) ON DELETE CASCADE,
    transaction_id text,
    error_code text NOT NULL,
    error_message text NOT NULL,
    attempts integer NOT NULL DEFAULT 1 CHECK (attempts > 0),
    first_failed_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_failed_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    resolved_at timestamptz,
    UNIQUE (run_id, delta_event_id)
);

CREATE INDEX delta_apply_failures_open_idx
    ON migration.delta_apply_failures (run_id, last_failed_at, id)
    WHERE resolved_at IS NULL;

REVOKE ALL ON migration.current_rows FROM PUBLIC;
REVOKE ALL ON migration.delta_apply_failures FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS migration.delta_apply_failures;
DROP TABLE IF EXISTS migration.current_rows;
