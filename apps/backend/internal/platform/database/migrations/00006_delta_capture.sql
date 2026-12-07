-- +goose Up
ALTER TABLE migration.delta_events
    ADD COLUMN run_id uuid REFERENCES migration.runs(id) ON DELETE CASCADE,
    ADD COLUMN transaction_id text,
    ADD COLUMN event_index integer NOT NULL DEFAULT 0 CHECK (event_index >= 0),
    ADD COLUMN source_server_id integer,
    ADD COLUMN source_file text,
    ADD COLUMN source_log_position bigint;

-- +goose StatementBegin
DO $$
DECLARE
    latest_run uuid;
BEGIN
    IF EXISTS (SELECT 1 FROM migration.delta_events) THEN
        SELECT id INTO latest_run
        FROM migration.runs
        WHERE status = 'reconciled'
        ORDER BY started_at DESC
        LIMIT 1;
        IF latest_run IS NULL THEN
            RAISE EXCEPTION 'Cannot associate existing delta events with a migration run';
        END IF;
        UPDATE migration.delta_events SET run_id = latest_run WHERE run_id IS NULL;
    END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE migration.delta_events
    ALTER COLUMN run_id SET NOT NULL;

CREATE INDEX delta_events_run_table_idx
    ON migration.delta_events (run_id, table_name, captured_at, id);
CREATE INDEX delta_events_transaction_idx
    ON migration.delta_events (run_id, transaction_id, event_index);

CREATE TABLE migration.delta_checkpoints (
    run_id uuid NOT NULL REFERENCES migration.runs(id) ON DELETE CASCADE,
    stream_name text NOT NULL,
    source_file text NOT NULL,
    source_position bigint NOT NULL CHECK (source_position >= 4),
    source_server_id integer,
    last_transaction_id text,
    captured_events bigint NOT NULL DEFAULT 0 CHECK (captured_events >= 0),
    last_event_at timestamptz,
    started_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (run_id, stream_name),
    CONSTRAINT delta_checkpoints_stream_not_blank CHECK (btrim(stream_name) <> ''),
    CONSTRAINT delta_checkpoints_file_not_blank CHECK (btrim(source_file) <> '')
);

CREATE TABLE migration.delta_schema_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id uuid NOT NULL REFERENCES migration.runs(id) ON DELETE CASCADE,
    source_position text NOT NULL UNIQUE,
    source_file text NOT NULL,
    source_log_position bigint NOT NULL,
    database_name text,
    statement_sha256 char(64) NOT NULL,
    statement_class varchar(24) NOT NULL,
    captured_at timestamptz NOT NULL,
    reviewed_at timestamptz,
    review_notes text,
    CONSTRAINT delta_schema_events_class_valid CHECK (
        statement_class IN ('alter', 'create', 'drop', 'rename', 'truncate', 'other')
    )
);

CREATE INDEX delta_schema_events_unreviewed_idx
    ON migration.delta_schema_events (captured_at, id) WHERE reviewed_at IS NULL;

REVOKE ALL ON migration.delta_checkpoints FROM PUBLIC;
REVOKE ALL ON migration.delta_schema_events FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS migration.delta_schema_events;
DROP TABLE IF EXISTS migration.delta_checkpoints;
DROP INDEX IF EXISTS migration.delta_events_transaction_idx;
DROP INDEX IF EXISTS migration.delta_events_run_table_idx;
ALTER TABLE migration.delta_events
    DROP COLUMN IF EXISTS source_log_position,
    DROP COLUMN IF EXISTS source_file,
    DROP COLUMN IF EXISTS source_server_id,
    DROP COLUMN IF EXISTS event_index,
    DROP COLUMN IF EXISTS transaction_id,
    DROP COLUMN IF EXISTS run_id;
