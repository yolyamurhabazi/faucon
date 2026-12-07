-- +goose Up
CREATE TABLE migration.cdc_worker_heartbeats (
    worker_name text PRIMARY KEY,
    worker_kind varchar(16) NOT NULL CHECK (worker_kind IN ('capture', 'apply', 'watchdog')),
    run_id uuid NOT NULL REFERENCES migration.runs(id) ON DELETE CASCADE,
    status varchar(16) NOT NULL CHECK (status IN ('starting', 'healthy', 'stopped', 'failed')),
    process_id integer NOT NULL CHECK (process_id > 0),
    started_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    heartbeat_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_success_at timestamptz,
    stopped_at timestamptz,
    details jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(details) = 'object')
);
CREATE INDEX cdc_worker_heartbeats_health_idx
    ON migration.cdc_worker_heartbeats (worker_kind, status, heartbeat_at DESC);
COMMENT ON TABLE migration.cdc_worker_heartbeats IS
    'Operational liveness only. No source credentials, row payloads or private data are allowed.';
REVOKE ALL ON migration.cdc_worker_heartbeats FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS migration.cdc_worker_heartbeats;
