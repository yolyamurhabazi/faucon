-- +goose Up
ALTER TABLE professional.connections
    ALTER COLUMN source_legacy_id DROP NOT NULL,
    DROP CONSTRAINT professional_connection_source_valid,
    ADD CONSTRAINT professional_connection_source_valid CHECK (
        source_kind IN ('professional_connection','legacy_follow','professional_follow','native_connection','native_follow')
    );

CREATE UNIQUE INDEX professional_connections_native_pair_idx
    ON professional.connections (
        LEAST(requester_id,addressee_id),
        GREATEST(requester_id,addressee_id)
    )
    WHERE source_kind='native_connection' AND status IN ('pending','accepted');

CREATE UNIQUE INDEX professional_connections_native_follow_idx
    ON professional.connections(requester_id,addressee_id)
    WHERE source_kind='native_follow' AND status='accepted';

-- +goose Down
DROP INDEX IF EXISTS professional.professional_connections_native_follow_idx;
DROP INDEX IF EXISTS professional.professional_connections_native_pair_idx;

DELETE FROM professional.connections
WHERE source_kind IN ('native_connection','native_follow');

ALTER TABLE professional.connections
    DROP CONSTRAINT professional_connection_source_valid,
    ADD CONSTRAINT professional_connection_source_valid CHECK (
        source_kind IN ('professional_connection','legacy_follow','professional_follow')
    ),
    ALTER COLUMN source_legacy_id SET NOT NULL;
