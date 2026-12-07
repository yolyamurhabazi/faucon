-- +goose Up
CREATE SEQUENCE identity.native_account_deletion_request_legacy_id_seq
    AS bigint INCREMENT BY -1 START WITH -1 MINVALUE -9223372036854775807 MAXVALUE -1;

CREATE TABLE identity.account_deletion_requests (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE DEFAULT nextval('identity.native_account_deletion_request_legacy_id_seq'),
    account_id uuid NOT NULL UNIQUE REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    status varchar(16) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected','canceled')),
    administration_version bigint NOT NULL DEFAULT 1 CHECK (administration_version > 0),
    requested_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    reviewed_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    reviewed_at timestamptz,
    decision_reason varchar(1000),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT account_deletion_review_consistent CHECK (
        (status = 'pending' AND reviewed_at IS NULL AND reviewed_by IS NULL)
        OR (status = 'canceled' AND reviewed_at IS NOT NULL)
        OR (status IN ('approved','rejected') AND reviewed_at IS NOT NULL AND reviewed_by IS NOT NULL)
    )
);

CREATE INDEX account_deletion_requests_status_time_idx
    ON identity.account_deletion_requests (status, requested_at DESC);

COMMENT ON TABLE identity.account_deletion_requests IS 'Versioned account-erasure workflow. Approval soft-deletes access while preserving legally required records.';

-- The active source contains no delete_account_requests row. This assertion
-- prevents a future refresh from silently omitting source data.
-- +goose StatementBegin
DO $$
DECLARE source_count bigint;
BEGIN
    SELECT count(*) INTO source_count
    FROM migration.active_source_rows
    WHERE table_name = 'delete_account_requests';
    IF source_count <> 0 THEN
        RAISE EXCEPTION 'migration 98 expects 0 legacy delete_account_requests rows, found %', source_count;
    END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE IF EXISTS identity.account_deletion_requests;
DROP SEQUENCE IF EXISTS identity.native_account_deletion_request_legacy_id_seq;
