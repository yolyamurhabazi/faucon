-- +goose Up
CREATE VIEW migration.active_source_rows AS
SELECT run_id,
       table_name,
       source_key_sha256,
       source_key,
       payload,
       source_position,
       source_event_sha256,
       changed_at,
       updated_at
FROM migration.current_rows
WHERE deleted_at IS NULL;

REVOKE ALL ON migration.active_source_rows FROM PUBLIC;

-- +goose Down
DROP VIEW IF EXISTS migration.active_source_rows;
