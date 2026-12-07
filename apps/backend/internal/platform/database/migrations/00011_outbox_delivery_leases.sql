-- +goose Up
ALTER TABLE platform.outbox_events
    ADD COLUMN locked_at timestamptz,
    ADD COLUMN locked_by text,
    ADD COLUMN failed_at timestamptz;

ALTER TABLE platform.outbox_events
    ADD CONSTRAINT outbox_events_lock_consistent CHECK (
        (locked_at IS NULL AND locked_by IS NULL)
        OR (locked_at IS NOT NULL AND locked_by IS NOT NULL AND btrim(locked_by) <> '')
    ),
    ADD CONSTRAINT outbox_events_terminal_state_consistent CHECK (
        NOT (published_at IS NOT NULL AND failed_at IS NOT NULL)
    );

CREATE INDEX outbox_events_claim_idx
    ON platform.outbox_events (next_attempt_at, occurred_at, id)
    WHERE published_at IS NULL AND failed_at IS NULL;

-- +goose Down
DROP INDEX IF EXISTS platform.outbox_events_claim_idx;
ALTER TABLE platform.outbox_events
    DROP CONSTRAINT IF EXISTS outbox_events_terminal_state_consistent,
    DROP CONSTRAINT IF EXISTS outbox_events_lock_consistent,
    DROP COLUMN IF EXISTS failed_at,
    DROP COLUMN IF EXISTS locked_by,
    DROP COLUMN IF EXISTS locked_at;
