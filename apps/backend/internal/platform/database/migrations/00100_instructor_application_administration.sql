-- +goose Up
ALTER TABLE identity.instructor_applications
    ADD COLUMN administration_version bigint NOT NULL DEFAULT 1
        CHECK (administration_version > 0);

CREATE INDEX instructor_applications_administration_idx
    ON identity.instructor_applications(status,requested_role,submitted_at DESC,id DESC);

-- +goose Down
DROP INDEX IF EXISTS identity.instructor_applications_administration_idx;
ALTER TABLE identity.instructor_applications
    DROP COLUMN IF EXISTS administration_version;
