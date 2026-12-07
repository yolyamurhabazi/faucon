-- +goose Up
-- Native Go delivery events have no MySQL identity. Imported events preserve
-- their historical legacy identifier.
ALTER TABLE research.metric_events ALTER COLUMN legacy_id DROP NOT NULL;

-- A view/download is counted once per public file, event kind and anonymous
-- visitor within a UTC day. PostgreSQL remains authoritative under retries.
CREATE UNIQUE INDEX research_metric_events_file_daily_unique_idx
    ON research.metric_events (
        record_id,
        file_id,
        event_type,
        visitor_hash,
        ((occurred_at AT TIME ZONE 'UTC')::date)
    )
    WHERE file_id IS NOT NULL
      AND visitor_hash IS NOT NULL
      AND event_type IN ('download','file_view');

-- +goose Down
DROP INDEX IF EXISTS research.research_metric_events_file_daily_unique_idx;

-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS(SELECT 1 FROM research.metric_events WHERE legacy_id IS NULL) THEN
        RAISE EXCEPTION 'cannot restore required legacy metric identifiers while native events exist';
    END IF;
END;
$$;
-- +goose StatementEnd

ALTER TABLE research.metric_events ALTER COLUMN legacy_id SET NOT NULL;
