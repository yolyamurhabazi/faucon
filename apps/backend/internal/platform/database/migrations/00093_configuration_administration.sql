-- +goose Up
CREATE TABLE configuration.revisions (
    id smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL
);

INSERT INTO configuration.revisions(id, version)
VALUES (1, 1)
ON CONFLICT (id) DO NOTHING;

REVOKE ALL ON configuration.revisions FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS configuration.revisions;
