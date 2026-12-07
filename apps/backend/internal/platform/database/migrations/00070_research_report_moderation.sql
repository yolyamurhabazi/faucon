-- +goose Up
ALTER TABLE research.reports
    ALTER COLUMN legacy_id DROP NOT NULL,
    ALTER COLUMN record_id DROP NOT NULL,
    ADD COLUMN comment_id uuid REFERENCES research.comments(id) ON DELETE CASCADE,
    ADD COLUMN idempotency_key uuid;

UPDATE research.reports
SET idempotency_key=gen_random_uuid()
WHERE idempotency_key IS NULL;

ALTER TABLE research.reports
    ALTER COLUMN idempotency_key SET NOT NULL,
    ADD CONSTRAINT research_reports_exactly_one_target CHECK (
        (record_id IS NOT NULL AND comment_id IS NULL)
        OR (record_id IS NULL AND comment_id IS NOT NULL)
    ),
    ADD CONSTRAINT research_reports_reason_bounded CHECK (
        char_length(reason) BETWEEN 2 AND 40
    ),
    ADD CONSTRAINT research_reports_details_bounded CHECK (
        details IS NULL OR char_length(details) <= 2000
    );

CREATE UNIQUE INDEX research_reports_reporter_idempotency_idx
    ON research.reports(reporter_id,idempotency_key);
CREATE UNIQUE INDEX research_reports_open_record_idx
    ON research.reports(reporter_id,record_id)
    WHERE record_id IS NOT NULL AND status IN ('open','reviewing','appealed');
CREATE UNIQUE INDEX research_reports_open_comment_idx
    ON research.reports(reporter_id,comment_id)
    WHERE comment_id IS NOT NULL AND status IN ('open','reviewing','appealed');
CREATE INDEX research_reports_comment_idx
    ON research.reports(comment_id,created_at DESC)
    WHERE comment_id IS NOT NULL;

CREATE TABLE research.report_decisions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    report_id uuid NOT NULL REFERENCES research.reports(id) ON DELETE RESTRICT,
    moderator_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    action varchar(30) NOT NULL CHECK (action IN ('review','dismiss','resolve','hide_comment')),
    note text,
    idempotency_key uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT research_report_decisions_note_bounded CHECK (
        note IS NULL OR char_length(note) <= 2000
    ),
    UNIQUE(moderator_id,idempotency_key)
);

CREATE INDEX research_report_decisions_report_idx
    ON research.report_decisions(report_id,created_at,id);

COMMENT ON TABLE research.report_decisions IS
    'Append-only moderation decisions for community reports. Deletion is restricted by the report relation.';

-- +goose StatementBegin
CREATE FUNCTION research.prevent_report_decision_changes()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF current_setting('lms.research_report_qa_cleanup',true)='on' THEN
        RETURN OLD;
    END IF;
    RAISE EXCEPTION 'research report decisions are append-only';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER research_report_decisions_append_only
BEFORE UPDATE OR DELETE ON research.report_decisions
FOR EACH ROW EXECUTE FUNCTION research.prevent_report_decision_changes();

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM research.report_decisions)
       OR EXISTS (SELECT 1 FROM research.reports WHERE legacy_id IS NULL OR comment_id IS NOT NULL) THEN
        RAISE EXCEPTION 'cannot restore legacy Research reports while native reports or moderation decisions exist';
    END IF;
END $$;
-- +goose StatementEnd

DROP TRIGGER IF EXISTS research_report_decisions_append_only ON research.report_decisions;
DROP FUNCTION IF EXISTS research.prevent_report_decision_changes();
DROP TABLE IF EXISTS research.report_decisions;
DROP INDEX IF EXISTS research.research_reports_comment_idx;
DROP INDEX IF EXISTS research.research_reports_open_comment_idx;
DROP INDEX IF EXISTS research.research_reports_open_record_idx;
DROP INDEX IF EXISTS research.research_reports_reporter_idempotency_idx;

ALTER TABLE research.reports
    DROP CONSTRAINT IF EXISTS research_reports_details_bounded,
    DROP CONSTRAINT IF EXISTS research_reports_reason_bounded,
    DROP CONSTRAINT IF EXISTS research_reports_exactly_one_target,
    DROP COLUMN IF EXISTS idempotency_key,
    DROP COLUMN IF EXISTS comment_id,
    ALTER COLUMN record_id SET NOT NULL,
    ALTER COLUMN legacy_id SET NOT NULL;
