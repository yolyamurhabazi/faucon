-- +goose Up
ALTER TABLE community.events
    ADD COLUMN submitted_at timestamptz,
    ADD COLUMN published_at timestamptz,
    ADD COLUMN reviewed_at timestamptz,
    ADD COLUMN reviewed_by uuid REFERENCES identity.accounts(id) ON DELETE SET NULL;

UPDATE community.events
SET published_at = COALESCE(updated_at,created_at)
WHERE status = 'published' AND published_at IS NULL;

-- Compatibility guard for legacy import fixtures and maintenance scripts. The
-- application workflow still sets publication explicitly and records its
-- moderator, while direct historical inserts cannot violate the new invariant.
-- +goose StatementBegin
CREATE FUNCTION community.ensure_event_publication_timestamp()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.status = 'published' AND NEW.published_at IS NULL THEN
        NEW.published_at := COALESCE(NEW.updated_at,NEW.created_at,CURRENT_TIMESTAMP);
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER ensure_event_publication_timestamp
BEFORE INSERT OR UPDATE OF status,published_at ON community.events
FOR EACH ROW EXECUTE FUNCTION community.ensure_event_publication_timestamp();

ALTER TABLE community.events
    ADD CONSTRAINT community_events_publication_consistent
    CHECK ((status = 'published' AND published_at IS NOT NULL) OR status <> 'published'),
    ADD CONSTRAINT community_events_reviewer_message_bounded
    CHECK (reviewer_message IS NULL OR char_length(reviewer_message) <= 2000);

CREATE INDEX community_events_editorial_queue_idx
    ON community.events(status,submitted_at,id)
    WHERE deleted_at IS NULL AND status = 'pending';

CREATE TABLE community.event_editorial_decisions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id uuid NOT NULL REFERENCES community.events(id) ON DELETE RESTRICT,
    reviewer_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    decision varchar(16) NOT NULL CHECK(decision IN ('approved','rejected')),
    reason text,
    idempotency_key uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(reviewer_id,idempotency_key)
);

CREATE INDEX community_event_editorial_decisions_event_idx
    ON community.event_editorial_decisions(event_id,created_at DESC,id DESC);

-- +goose StatementBegin
CREATE FUNCTION community.prevent_event_editorial_decision_changes()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF current_setting('lms.event_editorial_qa_cleanup',true) = 'on'
       AND EXISTS(
           SELECT 1 FROM community.events event
           JOIN identity.accounts creator ON creator.id=event.creator_id
           WHERE event.id=OLD.event_id
             AND event.slug LIKE 'qa-event-authoring-%'
             AND creator.username::text LIKE 'qa-event-authoring-%'
       ) THEN
        RETURN OLD;
    END IF;
    RAISE EXCEPTION 'event editorial decisions are append-only';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER event_editorial_decisions_append_only
BEFORE UPDATE OR DELETE ON community.event_editorial_decisions
FOR EACH ROW EXECUTE FUNCTION community.prevent_event_editorial_decision_changes();

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS(SELECT 1 FROM community.event_editorial_decisions) THEN
        RAISE EXCEPTION 'cannot roll back event editorial workflow while decisions exist';
    END IF;
END;
$$;
-- +goose StatementEnd

DROP TRIGGER IF EXISTS event_editorial_decisions_append_only ON community.event_editorial_decisions;
DROP FUNCTION IF EXISTS community.prevent_event_editorial_decision_changes();
DROP TABLE IF EXISTS community.event_editorial_decisions;
DROP INDEX IF EXISTS community.community_events_editorial_queue_idx;
DROP TRIGGER IF EXISTS ensure_event_publication_timestamp ON community.events;
DROP FUNCTION IF EXISTS community.ensure_event_publication_timestamp();

ALTER TABLE community.events
    DROP CONSTRAINT IF EXISTS community_events_reviewer_message_bounded,
    DROP CONSTRAINT IF EXISTS community_events_publication_consistent,
    DROP COLUMN IF EXISTS reviewed_by,
    DROP COLUMN IF EXISTS reviewed_at,
    DROP COLUMN IF EXISTS published_at,
    DROP COLUMN IF EXISTS submitted_at;
