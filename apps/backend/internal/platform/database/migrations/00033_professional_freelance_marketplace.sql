-- +goose Up
CREATE TABLE professional.freelance_missions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    client_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    slug varchar(180) NOT NULL UNIQUE,
    title varchar(160) NOT NULL,
    description text NOT NULL,
    budget_min_minor bigint,
    budget_max_minor bigint,
    currency char(3) NOT NULL DEFAULT 'USD',
    budget_type varchar(16) NOT NULL DEFAULT 'fixed',
    deadline date,
    visibility varchar(16) NOT NULL DEFAULT 'public',
    status varchar(24) NOT NULL DEFAULT 'draft',
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamptz,
    CONSTRAINT freelance_mission_title_not_blank CHECK (btrim(title)<>''),
    CONSTRAINT freelance_mission_description_not_blank CHECK (btrim(description)<>''),
    CONSTRAINT freelance_mission_budget_nonnegative CHECK (budget_min_minor IS NULL OR budget_min_minor>=0),
    CONSTRAINT freelance_mission_budget_max_nonnegative CHECK (budget_max_minor IS NULL OR budget_max_minor>=0),
    CONSTRAINT freelance_mission_budget_ordered CHECK (budget_min_minor IS NULL OR budget_max_minor IS NULL OR budget_max_minor>=budget_min_minor),
    CONSTRAINT freelance_mission_currency_upper CHECK (currency=upper(currency)),
    CONSTRAINT freelance_mission_budget_type_valid CHECK (budget_type IN ('fixed','hourly','negotiable')),
    CONSTRAINT freelance_mission_visibility_valid CHECK (visibility IN ('public','connections','invited')),
    CONSTRAINT freelance_mission_status_valid CHECK (status IN ('draft','published','awarded','in_progress','completed','canceled'))
);

CREATE INDEX freelance_missions_public_idx ON professional.freelance_missions(created_at DESC,id DESC)
    WHERE status='published' AND visibility='public' AND deleted_at IS NULL;
CREATE INDEX freelance_missions_client_idx ON professional.freelance_missions(client_id,created_at DESC,id DESC)
    WHERE deleted_at IS NULL;

CREATE TABLE professional.freelance_services (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    freelancer_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    slug varchar(180) NOT NULL UNIQUE,
    title varchar(160) NOT NULL,
    description text NOT NULL,
    cover_path text,
    status varchar(16) NOT NULL DEFAULT 'draft',
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamptz,
    CONSTRAINT freelance_service_title_not_blank CHECK (btrim(title)<>''),
    CONSTRAINT freelance_service_description_not_blank CHECK (btrim(description)<>''),
    CONSTRAINT freelance_service_status_valid CHECK (status IN ('draft','published','paused'))
);

CREATE INDEX freelance_services_public_idx ON professional.freelance_services(created_at DESC,id DESC)
    WHERE status='published' AND deleted_at IS NULL;
CREATE INDEX freelance_services_freelancer_idx ON professional.freelance_services(freelancer_id,created_at DESC,id DESC)
    WHERE deleted_at IS NULL;

CREATE TABLE professional.freelance_service_packages (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    service_id uuid NOT NULL REFERENCES professional.freelance_services(id) ON DELETE CASCADE,
    tier varchar(16) NOT NULL,
    title varchar(120) NOT NULL,
    description text,
    price_minor bigint NOT NULL,
    currency char(3) NOT NULL DEFAULT 'USD',
    delivery_days integer NOT NULL,
    revisions integer NOT NULL DEFAULT 0,
    deliverables jsonb NOT NULL DEFAULT '[]'::jsonb,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(service_id,tier),
    CONSTRAINT freelance_service_package_tier_valid CHECK (tier IN ('basic','standard','premium')),
    CONSTRAINT freelance_service_package_title_not_blank CHECK (btrim(title)<>''),
    CONSTRAINT freelance_service_package_price_nonnegative CHECK (price_minor>=0),
    CONSTRAINT freelance_service_package_currency_upper CHECK (currency=upper(currency)),
    CONSTRAINT freelance_service_package_delivery_valid CHECK (delivery_days BETWEEN 1 AND 365),
    CONSTRAINT freelance_service_package_revisions_valid CHECK (revisions BETWEEN 0 AND 99),
    CONSTRAINT freelance_service_package_deliverables_array CHECK (jsonb_typeof(deliverables)='array')
);

CREATE TABLE professional.freelance_proposals (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    mission_id uuid NOT NULL REFERENCES professional.freelance_missions(id) ON DELETE CASCADE,
    freelancer_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    amount_minor bigint NOT NULL,
    currency char(3) NOT NULL,
    delivery_days integer NOT NULL,
    cover_letter text NOT NULL,
    status varchar(16) NOT NULL DEFAULT 'submitted',
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(mission_id,freelancer_id),
    CONSTRAINT freelance_proposal_amount_nonnegative CHECK (amount_minor>=0),
    CONSTRAINT freelance_proposal_currency_upper CHECK (currency=upper(currency)),
    CONSTRAINT freelance_proposal_delivery_valid CHECK (delivery_days BETWEEN 1 AND 365),
    CONSTRAINT freelance_proposal_cover_not_blank CHECK (btrim(cover_letter)<>''),
    CONSTRAINT freelance_proposal_status_valid CHECK (status IN ('submitted','shortlisted','accepted','rejected','withdrawn'))
);

CREATE INDEX freelance_proposals_freelancer_idx ON professional.freelance_proposals(freelancer_id,created_at DESC,id DESC);

CREATE TABLE professional.freelance_contracts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    client_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    freelancer_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    mission_id uuid REFERENCES professional.freelance_missions(id) ON DELETE RESTRICT,
    service_id uuid REFERENCES professional.freelance_services(id) ON DELETE RESTRICT,
    version integer NOT NULL DEFAULT 1,
    terms text NOT NULL,
    total_minor bigint NOT NULL,
    commission_minor bigint NOT NULL DEFAULT 0,
    currency char(3) NOT NULL,
    status varchar(24) NOT NULL DEFAULT 'draft',
    client_accepted_at timestamptz,
    freelancer_accepted_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamptz,
    CONSTRAINT freelance_contract_parties_differ CHECK (client_id<>freelancer_id),
    CONSTRAINT freelance_contract_source_present CHECK (mission_id IS NOT NULL OR service_id IS NOT NULL),
    CONSTRAINT freelance_contract_version_valid CHECK (version>=1),
    CONSTRAINT freelance_contract_terms_not_blank CHECK (btrim(terms)<>''),
    CONSTRAINT freelance_contract_total_nonnegative CHECK (total_minor>=0),
    CONSTRAINT freelance_contract_commission_valid CHECK (commission_minor>=0 AND commission_minor<=total_minor),
    CONSTRAINT freelance_contract_currency_upper CHECK (currency=upper(currency)),
    CONSTRAINT freelance_contract_status_valid CHECK (status IN ('draft','pending_acceptance','active','completed','canceled','disputed'))
);

CREATE UNIQUE INDEX freelance_contract_mission_unique ON professional.freelance_contracts(mission_id)
    WHERE mission_id IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX freelance_contracts_client_idx ON professional.freelance_contracts(client_id,created_at DESC,id DESC) WHERE deleted_at IS NULL;
CREATE INDEX freelance_contracts_freelancer_idx ON professional.freelance_contracts(freelancer_id,created_at DESC,id DESC) WHERE deleted_at IS NULL;

CREATE TABLE professional.freelance_milestones (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    contract_id uuid NOT NULL REFERENCES professional.freelance_contracts(id) ON DELETE CASCADE,
    title varchar(160) NOT NULL,
    description text,
    amount_minor bigint NOT NULL,
    due_date date,
    status varchar(24) NOT NULL DEFAULT 'pending',
    delivery_note text,
    delivery_url text,
    submitted_at timestamptz,
    approved_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT freelance_milestone_title_not_blank CHECK (btrim(title)<>''),
    CONSTRAINT freelance_milestone_amount_positive CHECK (amount_minor>0),
    CONSTRAINT freelance_milestone_status_valid CHECK (status IN ('pending','funding_pending','funded','submitted','revision_requested','approved','released','refunded','disputed'))
);

CREATE INDEX freelance_milestones_contract_idx ON professional.freelance_milestones(contract_id,created_at,id);

CREATE TABLE professional.marketplace_payment_ledger (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    contract_id uuid NOT NULL REFERENCES professional.freelance_contracts(id) ON DELETE RESTRICT,
    milestone_id uuid REFERENCES professional.freelance_milestones(id) ON DELETE SET NULL,
    provider varchar(80),
    provider_reference text,
    idempotency_key text NOT NULL UNIQUE,
    operation varchar(16) NOT NULL,
    amount_minor bigint NOT NULL,
    currency char(3) NOT NULL,
    status varchar(16) NOT NULL DEFAULT 'pending',
    metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT marketplace_ledger_operation_valid CHECK (operation IN ('authorize','capture','release','refund','fee','payout')),
    CONSTRAINT marketplace_ledger_amount_nonnegative CHECK (amount_minor>=0),
    CONSTRAINT marketplace_ledger_currency_upper CHECK (currency=upper(currency)),
    CONSTRAINT marketplace_ledger_status_valid CHECK (status IN ('pending','processing','succeeded','failed','reversed')),
    CONSTRAINT marketplace_ledger_metadata_object CHECK (jsonb_typeof(metadata)='object')
);

CREATE TABLE professional.freelance_disputes (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    contract_id uuid NOT NULL REFERENCES professional.freelance_contracts(id) ON DELETE RESTRICT,
    milestone_id uuid REFERENCES professional.freelance_milestones(id) ON DELETE SET NULL,
    opened_by uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    moderator_id uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    reason text NOT NULL,
    resolution text,
    status varchar(16) NOT NULL DEFAULT 'open',
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT freelance_dispute_reason_not_blank CHECK (btrim(reason)<>''),
    CONSTRAINT freelance_dispute_status_valid CHECK (status IN ('open','under_review','resolved','closed'))
);

REVOKE ALL ON ALL TABLES IN SCHEMA professional FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS professional.freelance_disputes;
DROP TABLE IF EXISTS professional.marketplace_payment_ledger;
DROP TABLE IF EXISTS professional.freelance_milestones;
DROP TABLE IF EXISTS professional.freelance_contracts;
DROP TABLE IF EXISTS professional.freelance_proposals;
DROP TABLE IF EXISTS professional.freelance_service_packages;
DROP TABLE IF EXISTS professional.freelance_services;
DROP TABLE IF EXISTS professional.freelance_missions;
