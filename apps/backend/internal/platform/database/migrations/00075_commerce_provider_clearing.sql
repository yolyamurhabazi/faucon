-- +goose Up
ALTER TABLE commerce.ledger_accounts DROP CONSTRAINT commerce_ledger_account_purpose_valid;
ALTER TABLE commerce.ledger_accounts ADD CONSTRAINT commerce_ledger_account_purpose_valid
    CHECK (purpose IN ('offline_clearing','provider_clearing','seller_payable','tax_payable','platform_revenue','refund_liability','buyer_wallet'));

-- +goose Down
UPDATE commerce.ledger_accounts SET purpose='offline_clearing' WHERE purpose='provider_clearing';
ALTER TABLE commerce.ledger_accounts DROP CONSTRAINT commerce_ledger_account_purpose_valid;
ALTER TABLE commerce.ledger_accounts ADD CONSTRAINT commerce_ledger_account_purpose_valid
    CHECK (purpose IN ('offline_clearing','seller_payable','tax_payable','platform_revenue','refund_liability','buyer_wallet'));
