-- +goose Up
CREATE TABLE commerce.payment_webhook_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    provider varchar(64) NOT NULL,
    provider_event_id varchar(191) NOT NULL,
    provider_reference text NOT NULL,
    event_type varchar(32) NOT NULL,
    amount_minor bigint NOT NULL CHECK (amount_minor >= 0),
    currency char(3) NOT NULL,
    payload_hash char(64) NOT NULL,
    signature_hash char(64) NOT NULL,
    processing_status varchar(24) NOT NULL DEFAULT 'received',
    error_code varchar(64),
    received_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    processed_at timestamptz,
    CONSTRAINT commerce_payment_webhook_provider_event_unique UNIQUE(provider,provider_event_id),
    CONSTRAINT commerce_payment_webhook_event_valid CHECK(event_type IN ('payment.authorized','payment.captured','payment.failed','payment.cancelled')),
    CONSTRAINT commerce_payment_webhook_status_valid CHECK(processing_status IN ('received','processed','ignored','failed')),
    CONSTRAINT commerce_payment_webhook_currency_upper CHECK(currency=upper(currency))
);
CREATE INDEX commerce_payment_webhook_reference_idx ON commerce.payment_webhook_events(provider,provider_reference,received_at DESC);
COMMENT ON TABLE commerce.payment_webhook_events IS 'Reçus dédupliqués sans charge utile brute. La signature est vérifiée avant toute transition financière.';
REVOKE ALL ON commerce.payment_webhook_events FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS commerce.payment_webhook_events;
