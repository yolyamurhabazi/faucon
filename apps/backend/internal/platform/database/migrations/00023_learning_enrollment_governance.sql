-- +goose Up
ALTER TABLE learning.enrollments
    ADD COLUMN revoked_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    ADD COLUMN revocation_reason text,
    ADD COLUMN access_updated_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    ADD COLUMN status_changed_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP;

UPDATE learning.enrollments
SET status_changed_at = COALESCE(revoked_at, completed_at, updated_at, created_at),
    revoked_at = CASE
        WHEN status = 'revoked' AND revoked_at IS NULL THEN COALESCE(updated_at, created_at)
        ELSE revoked_at
    END,
    revocation_reason = CASE
        WHEN status = 'revoked' AND revocation_reason IS NULL THEN 'Migrated access revocation'
        ELSE revocation_reason
    END;

ALTER TABLE learning.enrollments
    ADD CONSTRAINT learning_enrollment_revocation_reason_length
        CHECK (revocation_reason IS NULL OR length(revocation_reason) <= 500),
    ADD CONSTRAINT learning_enrollment_revocation_consistent
        CHECK (
            (status = 'revoked' AND revoked_at IS NOT NULL)
            OR status <> 'revoked'
        );

CREATE INDEX learning_enrollments_admin_status_idx
    ON learning.enrollments (status, status_changed_at DESC, id);

COMMENT ON COLUMN learning.enrollments.revocation_reason IS
    'Administrative reason kept for audit; never exposed to the learner catalogue.';
COMMENT ON COLUMN learning.enrollments.access_updated_by IS
    'Administrator who last changed the access period or restored access.';

REVOKE ALL ON learning.enrollments FROM PUBLIC;

-- +goose Down
DROP INDEX IF EXISTS learning.learning_enrollments_admin_status_idx;
ALTER TABLE learning.enrollments
    DROP CONSTRAINT IF EXISTS learning_enrollment_revocation_consistent,
    DROP CONSTRAINT IF EXISTS learning_enrollment_revocation_reason_length,
    DROP COLUMN IF EXISTS status_changed_at,
    DROP COLUMN IF EXISTS access_updated_by,
    DROP COLUMN IF EXISTS revocation_reason,
    DROP COLUMN IF EXISTS revoked_by;
