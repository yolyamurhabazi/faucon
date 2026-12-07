-- +goose Up
ALTER TABLE commerce.discount_codes
    ADD COLUMN currency char(3) NOT NULL DEFAULT 'USD',
    ADD CONSTRAINT commerce_discount_code_currency_valid
        CHECK (currency = upper(currency) AND currency ~ '^[A-Z]{3}$');

CREATE INDEX commerce_discount_codes_currency_status_idx
    ON commerce.discount_codes(currency,status,expires_at,id);

-- +goose Down
DROP INDEX IF EXISTS commerce.commerce_discount_codes_currency_status_idx;
ALTER TABLE commerce.discount_codes
    DROP CONSTRAINT IF EXISTS commerce_discount_code_currency_valid,
    DROP COLUMN IF EXISTS currency;
