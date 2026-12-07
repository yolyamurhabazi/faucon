-- +goose Up
CREATE UNIQUE INDEX commerce_offline_requests_account_reference_idx
    ON commerce.offline_payment_requests(offline_account_id,lower(reference_number));

-- +goose Down
DROP INDEX IF EXISTS commerce.commerce_offline_requests_account_reference_idx;
