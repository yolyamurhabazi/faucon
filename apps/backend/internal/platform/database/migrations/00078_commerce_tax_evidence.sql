-- +goose Up
CREATE TABLE commerce.tax_rules (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    country_code char(2) NOT NULL,
    tax_class varchar(32) NOT NULL,
    name varchar(120) NOT NULL,
    rate_basis_points integer NOT NULL CHECK(rate_basis_points BETWEEN 0 AND 10000),
    status varchar(16) NOT NULL DEFAULT 'active' CHECK(status IN ('active','inactive')),
    valid_from timestamptz NOT NULL,
    valid_until timestamptz,
    created_by uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT commerce_tax_rule_country_upper CHECK(country_code=upper(country_code) AND country_code~'^[A-Z]{2}$'),
    CONSTRAINT commerce_tax_rule_class_valid CHECK(tax_class IN ('course','bundle','event_ticket','digital_product','physical_product')),
    CONSTRAINT commerce_tax_rule_name_not_blank CHECK(btrim(name)<>''),
    CONSTRAINT commerce_tax_rule_period_valid CHECK(valid_until IS NULL OR valid_until>valid_from)
);

CREATE INDEX commerce_tax_rules_resolution_idx
    ON commerce.tax_rules(country_code,tax_class,valid_from DESC,id)
    WHERE status='active';

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION commerce.guard_tax_rule_overlap()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.status='active' THEN
        PERFORM pg_advisory_xact_lock(hashtextextended('commerce.tax-rule:'||NEW.country_code||':'||NEW.tax_class,0));
        IF EXISTS(
            SELECT 1 FROM commerce.tax_rules value
            WHERE value.id<>NEW.id AND value.status='active'
              AND value.country_code=NEW.country_code AND value.tax_class=NEW.tax_class
              AND tstzrange(value.valid_from,value.valid_until,'[)') && tstzrange(NEW.valid_from,NEW.valid_until,'[)')
        ) THEN
            RAISE EXCEPTION 'active tax rule periods cannot overlap' USING ERRCODE='23505',CONSTRAINT='commerce_tax_rules_active_period_unique';
        END IF;
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER commerce_tax_rules_no_overlap
BEFORE INSERT OR UPDATE ON commerce.tax_rules
FOR EACH ROW EXECUTE FUNCTION commerce.guard_tax_rule_overlap();

ALTER TABLE commerce.orders
    ADD COLUMN tax_country char(2),
    ADD COLUMN tax_evidence_source varchar(32),
    ADD COLUMN tax_calculation_version smallint NOT NULL DEFAULT 1;

ALTER TABLE commerce.orders
    ADD CONSTRAINT commerce_order_tax_country_valid CHECK(tax_country IS NULL OR (tax_country=upper(tax_country) AND tax_country~'^[A-Z]{2}$')),
    ADD CONSTRAINT commerce_order_tax_evidence_valid CHECK(
        (tax_country IS NULL AND tax_evidence_source IS NULL)
        OR (tax_country IS NOT NULL AND tax_evidence_source IN ('customer_declared','shipping_address'))
    ),
    ADD CONSTRAINT commerce_order_tax_version_valid CHECK(tax_calculation_version>0);

ALTER TABLE commerce.order_items
    ADD COLUMN tax_rule_id uuid REFERENCES commerce.tax_rules(id) ON DELETE RESTRICT,
    ADD COLUMN tax_country_snapshot char(2),
    ADD COLUMN tax_name_snapshot varchar(120),
    ADD COLUMN tax_rate_basis_points_snapshot integer NOT NULL DEFAULT 0,
    ADD COLUMN tax_base_minor bigint NOT NULL DEFAULT 0;

UPDATE commerce.order_items
SET tax_name_snapshot='Taxe catalogue historique',
    tax_base_minor=subtotal_minor-discount_minor,
    tax_rate_basis_points_snapshot=LEAST(10000,GREATEST(1,round(tax_minor::numeric*10000/NULLIF(subtotal_minor-discount_minor,0))::integer))
WHERE tax_minor>0 AND subtotal_minor>discount_minor;

ALTER TABLE commerce.order_items
    ADD CONSTRAINT commerce_order_item_tax_country_valid CHECK(tax_country_snapshot IS NULL OR (tax_country_snapshot=upper(tax_country_snapshot) AND tax_country_snapshot~'^[A-Z]{2}$')),
    ADD CONSTRAINT commerce_order_item_tax_rate_valid CHECK(tax_rate_basis_points_snapshot BETWEEN 0 AND 10000),
    ADD CONSTRAINT commerce_order_item_tax_base_valid CHECK(tax_base_minor>=0),
    ADD CONSTRAINT commerce_order_item_tax_snapshot_consistent CHECK(
        (tax_minor=0 AND tax_rule_id IS NULL AND tax_name_snapshot IS NULL AND tax_rate_basis_points_snapshot=0)
        OR (tax_name_snapshot IS NOT NULL AND btrim(tax_name_snapshot)<>'' AND tax_base_minor>0 AND tax_rate_basis_points_snapshot>0)
    );

CREATE TABLE commerce.tax_document_counters (
    document_year integer PRIMARY KEY CHECK(document_year BETWEEN 2000 AND 9999),
    last_sequence bigint NOT NULL CHECK(last_sequence>=0),
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE commerce.tax_documents (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    document_number varchar(48) NOT NULL UNIQUE,
    document_type varchar(16) NOT NULL CHECK(document_type IN ('receipt','credit_note')),
    order_id uuid NOT NULL REFERENCES commerce.orders(id) ON DELETE CASCADE,
    refund_id uuid REFERENCES commerce.refunds(id) ON DELETE CASCADE,
    original_document_id uuid REFERENCES commerce.tax_documents(id) ON DELETE CASCADE,
    buyer_account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    status varchar(16) NOT NULL DEFAULT 'issued' CHECK(status='issued'),
    currency char(3) NOT NULL,
    subtotal_minor bigint NOT NULL CHECK(subtotal_minor>=0),
    discount_minor bigint NOT NULL CHECK(discount_minor>=0),
    tax_minor bigint NOT NULL CHECK(tax_minor>=0),
    shipping_minor bigint NOT NULL CHECK(shipping_minor>=0),
    total_minor bigint NOT NULL CHECK(total_minor>=0),
    tax_country char(2),
    issuer_snapshot jsonb NOT NULL,
    buyer_snapshot jsonb NOT NULL,
    content_sha256 char(64) NOT NULL,
    issued_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT commerce_tax_document_currency_upper CHECK(currency=upper(currency)),
    CONSTRAINT commerce_tax_document_country_valid CHECK(tax_country IS NULL OR (tax_country=upper(tax_country) AND tax_country~'^[A-Z]{2}$')),
    CONSTRAINT commerce_tax_document_snapshots_object CHECK(jsonb_typeof(issuer_snapshot)='object' AND jsonb_typeof(buyer_snapshot)='object'),
    CONSTRAINT commerce_tax_document_hash_valid CHECK(content_sha256~'^[0-9a-f]{64}$'),
    CONSTRAINT commerce_tax_document_totals_consistent CHECK(discount_minor<=subtotal_minor AND total_minor=subtotal_minor-discount_minor+tax_minor+shipping_minor),
    CONSTRAINT commerce_tax_document_type_links CHECK(
        (document_type='receipt' AND refund_id IS NULL AND original_document_id IS NULL)
        OR (document_type='credit_note' AND refund_id IS NOT NULL AND original_document_id IS NOT NULL)
    )
);

CREATE UNIQUE INDEX commerce_tax_documents_order_receipt_idx
    ON commerce.tax_documents(order_id) WHERE document_type='receipt';
CREATE UNIQUE INDEX commerce_tax_documents_refund_credit_idx
    ON commerce.tax_documents(refund_id) WHERE document_type='credit_note';
CREATE INDEX commerce_tax_documents_buyer_issued_idx
    ON commerce.tax_documents(buyer_account_id,issued_at DESC,id DESC);

CREATE TABLE commerce.tax_document_lines (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    document_id uuid NOT NULL REFERENCES commerce.tax_documents(id) ON DELETE CASCADE,
    order_item_id uuid NOT NULL REFERENCES commerce.order_items(id) ON DELETE CASCADE,
    sequence smallint NOT NULL CHECK(sequence>0),
    description text NOT NULL CHECK(btrim(description)<>''),
    quantity integer NOT NULL CHECK(quantity>0),
    subtotal_minor bigint NOT NULL CHECK(subtotal_minor>=0),
    discount_minor bigint NOT NULL CHECK(discount_minor>=0),
    tax_base_minor bigint NOT NULL CHECK(tax_base_minor>=0),
    tax_minor bigint NOT NULL CHECK(tax_minor>=0),
    shipping_minor bigint NOT NULL CHECK(shipping_minor>=0),
    total_minor bigint NOT NULL CHECK(total_minor>=0),
    tax_name varchar(120),
    tax_rate_basis_points integer NOT NULL CHECK(tax_rate_basis_points BETWEEN 0 AND 10000),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT commerce_tax_document_line_unique UNIQUE(document_id,sequence),
    CONSTRAINT commerce_tax_document_line_totals CHECK(discount_minor<=subtotal_minor AND total_minor=subtotal_minor-discount_minor+tax_minor+shipping_minor)
);

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION commerce.guard_tax_document_mutation()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF current_database() LIKE '%\_test' ESCAPE '\' AND (
        pg_trigger_depth()>1
        OR current_setting('lms.allow_tax_maintenance',true)='true'
        OR current_setting('lms.allow_ledger_maintenance',true)='true'
    ) THEN
        RETURN CASE WHEN TG_OP='DELETE' THEN OLD ELSE NEW END;
    END IF;
    RAISE EXCEPTION 'issued tax evidence is immutable' USING ERRCODE='23514';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER commerce_tax_documents_immutable
BEFORE UPDATE OR DELETE ON commerce.tax_documents
FOR EACH ROW EXECUTE FUNCTION commerce.guard_tax_document_mutation();
CREATE TRIGGER commerce_tax_document_lines_immutable
BEFORE UPDATE OR DELETE ON commerce.tax_document_lines
FOR EACH ROW EXECUTE FUNCTION commerce.guard_tax_document_mutation();

COMMENT ON TABLE commerce.tax_rules IS 'Versioned jurisdiction rules. Overlapping active periods for the same country and tax class are rejected.';
COMMENT ON TABLE commerce.tax_documents IS 'Immutable transaction receipts and credit notes. They are evidence snapshots, not an unsupported claim of government certification.';
COMMENT ON COLUMN commerce.tax_documents.content_sha256 IS 'Deterministic digest of the immutable financial and identity snapshot used to detect any corruption.';

REVOKE ALL ON commerce.tax_rules,commerce.tax_document_counters,commerce.tax_documents,commerce.tax_document_lines FROM PUBLIC;

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS(SELECT 1 FROM commerce.tax_documents) OR EXISTS(SELECT 1 FROM commerce.tax_rules) THEN
        RAISE EXCEPTION 'cannot rollback tax evidence while tax documents or rules exist';
    END IF;
END $$;
-- +goose StatementEnd

DROP TRIGGER IF EXISTS commerce_tax_document_lines_immutable ON commerce.tax_document_lines;
DROP TRIGGER IF EXISTS commerce_tax_documents_immutable ON commerce.tax_documents;
DROP FUNCTION IF EXISTS commerce.guard_tax_document_mutation();
DROP TABLE commerce.tax_document_lines;
DROP TABLE commerce.tax_documents;
DROP TABLE commerce.tax_document_counters;
ALTER TABLE commerce.order_items
    DROP CONSTRAINT commerce_order_item_tax_snapshot_consistent,
    DROP CONSTRAINT commerce_order_item_tax_base_valid,
    DROP CONSTRAINT commerce_order_item_tax_rate_valid,
    DROP CONSTRAINT commerce_order_item_tax_country_valid,
    DROP COLUMN tax_base_minor,
    DROP COLUMN tax_rate_basis_points_snapshot,
    DROP COLUMN tax_name_snapshot,
    DROP COLUMN tax_country_snapshot,
    DROP COLUMN tax_rule_id;
ALTER TABLE commerce.orders
    DROP CONSTRAINT commerce_order_tax_version_valid,
    DROP CONSTRAINT commerce_order_tax_evidence_valid,
    DROP CONSTRAINT commerce_order_tax_country_valid,
    DROP COLUMN tax_calculation_version,
    DROP COLUMN tax_evidence_source,
    DROP COLUMN tax_country;
DROP TRIGGER IF EXISTS commerce_tax_rules_no_overlap ON commerce.tax_rules;
DROP FUNCTION IF EXISTS commerce.guard_tax_rule_overlap();
DROP TABLE commerce.tax_rules;
