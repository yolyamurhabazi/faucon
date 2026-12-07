-- +goose Up
ALTER TABLE community.event_ticket_sales
    ADD COLUMN checked_in_at timestamptz,
    ADD COLUMN checked_in_by uuid REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    ADD CONSTRAINT community_event_ticket_sale_check_in_valid CHECK(
        (checked_in_at IS NULL AND checked_in_by IS NULL)
        OR (checked_in_at IS NOT NULL AND checked_in_by IS NOT NULL)
    );

CREATE INDEX community_event_ticket_sales_wallet_idx
    ON community.event_ticket_sales(buyer_id,status,paid_at DESC,id DESC);
CREATE INDEX community_event_ticket_sales_check_in_idx
    ON community.event_ticket_sales(ticket_id,checked_in_at DESC,id DESC)
    WHERE checked_in_at IS NOT NULL;

CREATE TABLE community.event_ticket_check_in_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_sale_id uuid NOT NULL REFERENCES community.event_ticket_sales(id) ON DELETE RESTRICT,
    event_id uuid NOT NULL REFERENCES community.events(id) ON DELETE RESTRICT,
    actor_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    action varchar(16) NOT NULL CHECK(action IN ('check_in','reverse')),
    reason text,
    idempotency_key uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT community_event_ticket_check_in_reason_valid CHECK(
        (action='check_in' AND reason IS NULL)
        OR (action='reverse' AND btrim(COALESCE(reason,''))<>'')
    ),
    UNIQUE(actor_id,idempotency_key)
);

CREATE INDEX community_event_ticket_check_in_events_sale_idx
    ON community.event_ticket_check_in_events(ticket_sale_id,created_at DESC,id DESC);
CREATE INDEX community_event_ticket_check_in_events_event_idx
    ON community.event_ticket_check_in_events(event_id,created_at DESC,id DESC);

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS(SELECT 1 FROM community.event_ticket_check_in_events)
       OR EXISTS(SELECT 1 FROM community.event_ticket_sales WHERE checked_in_at IS NOT NULL OR checked_in_by IS NOT NULL) THEN
        RAISE EXCEPTION 'cannot rollback event ticket check-in migration while check-in data exists';
    END IF;
END $$;
-- +goose StatementEnd

DROP TABLE community.event_ticket_check_in_events;
DROP INDEX community.community_event_ticket_sales_check_in_idx;
DROP INDEX community.community_event_ticket_sales_wallet_idx;
ALTER TABLE community.event_ticket_sales
    DROP CONSTRAINT community_event_ticket_sale_check_in_valid,
    DROP COLUMN checked_in_by,
    DROP COLUMN checked_in_at;
