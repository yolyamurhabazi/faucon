-- +goose Up
-- Native Go authoring uses UUID identities and therefore has no MySQL legacy
-- identifier. Imported rows keep their legacy identifiers unchanged.
ALTER TABLE research.records ALTER COLUMN legacy_id DROP NOT NULL;
ALTER TABLE research.record_translations ALTER COLUMN legacy_id DROP NOT NULL;
ALTER TABLE research.record_subjects ALTER COLUMN legacy_id DROP NOT NULL;
ALTER TABLE research.keywords ALTER COLUMN legacy_id DROP NOT NULL;
ALTER TABLE research.contributors ALTER COLUMN legacy_id DROP NOT NULL;
ALTER TABLE research.affiliations ALTER COLUMN legacy_id DROP NOT NULL;
ALTER TABLE research.identifiers ALTER COLUMN legacy_id DROP NOT NULL;
ALTER TABLE research.versions ALTER COLUMN legacy_id DROP NOT NULL;
ALTER TABLE research.editorial_decisions ALTER COLUMN legacy_id DROP NOT NULL;

ALTER TABLE research.records
    ADD COLUMN reviewer_message text,
    ADD COLUMN reviewed_at timestamptz,
    ADD COLUMN reviewed_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    ADD CONSTRAINT research_records_reviewer_message_bounded
        CHECK (reviewer_message IS NULL OR char_length(reviewer_message) <= 10000);

ALTER TABLE research.editorial_decisions
    ADD COLUMN idempotency_key uuid;

CREATE UNIQUE INDEX research_editorial_decisions_idempotency_idx
    ON research.editorial_decisions(actor_id,idempotency_key)
    WHERE idempotency_key IS NOT NULL;

CREATE INDEX research_records_editorial_queue_idx
    ON research.records(status,submitted_at,id)
    WHERE deleted_at IS NULL AND status='submitted';

-- +goose StatementBegin
CREATE FUNCTION research.ensure_research_publication_timestamp()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.status IN ('published','withdrawn','retracted') AND NEW.published_at IS NULL THEN
        NEW.published_at := COALESCE(NEW.updated_at,NEW.created_at,CURRENT_TIMESTAMP);
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER ensure_research_publication_timestamp
BEFORE INSERT OR UPDATE OF status,published_at ON research.records
FOR EACH ROW EXECUTE FUNCTION research.ensure_research_publication_timestamp();

-- Editorial history is immutable. A narrowly scoped switch exists only so
-- integration proofs can remove their own qa-research-authoring-* fixtures.
-- +goose StatementBegin
CREATE FUNCTION research.prevent_editorial_decision_changes()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF current_setting('lms.research_editorial_qa_cleanup',true)='on'
       AND EXISTS(
           SELECT 1 FROM research.records record
           JOIN identity.accounts owner ON owner.id=record.owner_id
           WHERE record.id=OLD.record_id
             AND record.slug LIKE 'qa-research-authoring-%'
             AND owner.username::text LIKE 'qa-research-authoring-%'
       ) THEN
        RETURN OLD;
    END IF;
    RAISE EXCEPTION 'research editorial decisions are append-only';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER research_editorial_decisions_append_only
BEFORE UPDATE OR DELETE ON research.editorial_decisions
FOR EACH ROW EXECUTE FUNCTION research.prevent_editorial_decision_changes();

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS(SELECT 1 FROM research.editorial_decisions WHERE legacy_id IS NULL)
       OR EXISTS(SELECT 1 FROM research.records WHERE legacy_id IS NULL)
       OR EXISTS(SELECT 1 FROM research.record_translations WHERE legacy_id IS NULL)
       OR EXISTS(SELECT 1 FROM research.record_subjects WHERE legacy_id IS NULL)
       OR EXISTS(SELECT 1 FROM research.keywords WHERE legacy_id IS NULL)
       OR EXISTS(SELECT 1 FROM research.contributors WHERE legacy_id IS NULL)
       OR EXISTS(SELECT 1 FROM research.affiliations WHERE legacy_id IS NULL)
       OR EXISTS(SELECT 1 FROM research.identifiers WHERE legacy_id IS NULL)
       OR EXISTS(SELECT 1 FROM research.versions WHERE legacy_id IS NULL) THEN
        RAISE EXCEPTION 'cannot roll back native research authoring while native rows exist';
    END IF;
END;
$$;
-- +goose StatementEnd

DROP TRIGGER IF EXISTS research_editorial_decisions_append_only ON research.editorial_decisions;
DROP FUNCTION IF EXISTS research.prevent_editorial_decision_changes();
DROP TRIGGER IF EXISTS ensure_research_publication_timestamp ON research.records;
DROP FUNCTION IF EXISTS research.ensure_research_publication_timestamp();
DROP INDEX IF EXISTS research.research_records_editorial_queue_idx;
DROP INDEX IF EXISTS research.research_editorial_decisions_idempotency_idx;

ALTER TABLE research.editorial_decisions DROP COLUMN IF EXISTS idempotency_key;
ALTER TABLE research.records
    DROP CONSTRAINT IF EXISTS research_records_reviewer_message_bounded,
    DROP COLUMN IF EXISTS reviewed_by,
    DROP COLUMN IF EXISTS reviewed_at,
    DROP COLUMN IF EXISTS reviewer_message;

ALTER TABLE research.editorial_decisions ALTER COLUMN legacy_id SET NOT NULL;
ALTER TABLE research.versions ALTER COLUMN legacy_id SET NOT NULL;
ALTER TABLE research.identifiers ALTER COLUMN legacy_id SET NOT NULL;
ALTER TABLE research.affiliations ALTER COLUMN legacy_id SET NOT NULL;
ALTER TABLE research.contributors ALTER COLUMN legacy_id SET NOT NULL;
ALTER TABLE research.keywords ALTER COLUMN legacy_id SET NOT NULL;
ALTER TABLE research.record_subjects ALTER COLUMN legacy_id SET NOT NULL;
ALTER TABLE research.record_translations ALTER COLUMN legacy_id SET NOT NULL;
ALTER TABLE research.records ALTER COLUMN legacy_id SET NOT NULL;
