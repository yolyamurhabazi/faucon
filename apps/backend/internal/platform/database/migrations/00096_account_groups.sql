-- +goose Up
CREATE SEQUENCE identity.native_account_group_legacy_id_seq
    AS bigint INCREMENT BY -1 START WITH -1 MINVALUE -9223372036854775807 MAXVALUE -1;
CREATE SEQUENCE identity.native_account_group_commission_legacy_id_seq
    AS bigint INCREMENT BY -1 START WITH -1 MINVALUE -9223372036854775807 MAXVALUE -1;

CREATE TABLE identity.account_groups (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE DEFAULT nextval('identity.native_account_group_legacy_id_seq'),
    creator_account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    name varchar(64) NOT NULL,
    discount_percent numeric(5,2),
    status varchar(16) NOT NULL DEFAULT 'inactive' CHECK (status IN ('active','inactive')),
    administration_version bigint NOT NULL DEFAULT 1 CHECK (administration_version > 0),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT account_groups_name_not_blank CHECK (btrim(name) <> ''),
    CONSTRAINT account_groups_discount_valid CHECK (discount_percent IS NULL OR (discount_percent >= 0 AND discount_percent <= 100))
);

CREATE TABLE identity.account_group_members (
    group_id uuid NOT NULL REFERENCES identity.account_groups(id) ON DELETE CASCADE,
    account_id uuid NOT NULL UNIQUE REFERENCES identity.accounts(id) ON DELETE CASCADE,
    assigned_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (group_id, account_id)
);

CREATE TABLE identity.account_group_commissions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE DEFAULT nextval('identity.native_account_group_commission_legacy_id_seq'),
    group_id uuid NOT NULL REFERENCES identity.account_groups(id) ON DELETE CASCADE,
    source varchar(32) NOT NULL CHECK (source IN ('courses','bundles','virtual_products','physical_products','meetings','events','meeting_packages')),
    commission_type varchar(20) NOT NULL CHECK (commission_type IN ('percent','fixed_amount')),
    value numeric(18,3) NOT NULL CHECK (value >= 0),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (group_id, source),
    CONSTRAINT account_group_commission_percent_valid CHECK (commission_type <> 'percent' OR value <= 100)
);

CREATE TABLE identity.account_group_quotas (
    group_id uuid PRIMARY KEY REFERENCES identity.account_groups(id) ON DELETE CASCADE,
    instructors_count integer CHECK (instructors_count IS NULL OR instructors_count >= 0),
    students_count integer CHECK (students_count IS NULL OR students_count >= 0),
    courses_capacity integer CHECK (courses_capacity IS NULL OR courses_capacity >= 0),
    courses_count integer CHECK (courses_count IS NULL OR courses_count >= 0),
    meeting_count integer CHECK (meeting_count IS NULL OR meeting_count >= 0),
    product_count integer CHECK (product_count IS NULL OR product_count >= 0),
    events_count integer CHECK (events_count IS NULL OR events_count >= 0),
    meeting_packages_count integer CHECK (meeting_packages_count IS NULL OR meeting_packages_count >= 0),
    jobs_count integer CHECK (jobs_count IS NULL OR jobs_count >= 0),
    status varchar(16) NOT NULL DEFAULT 'disabled' CHECK (status IN ('disabled','active')),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX account_groups_status_created_idx ON identity.account_groups (status, created_at DESC);
CREATE INDEX account_groups_name_idx ON identity.account_groups (lower(name));
CREATE INDEX account_group_members_group_idx ON identity.account_group_members (group_id, assigned_at);

COMMENT ON TABLE identity.account_groups IS 'Administrative account segments migrated from the legacy groups module.';
COMMENT ON TABLE identity.account_group_members IS 'Single group membership per account, matching the legacy exclusivity rule.';
COMMENT ON TABLE identity.account_group_commissions IS 'Per-source commission overrides for an account group.';
COMMENT ON TABLE identity.account_group_quotas IS 'Optional subscription and publishing quotas inherited by group members.';

-- +goose Down
DROP TABLE IF EXISTS identity.account_group_quotas;
DROP TABLE IF EXISTS identity.account_group_commissions;
DROP TABLE IF EXISTS identity.account_group_members;
DROP TABLE IF EXISTS identity.account_groups;
DROP SEQUENCE IF EXISTS identity.native_account_group_commission_legacy_id_seq;
DROP SEQUENCE IF EXISTS identity.native_account_group_legacy_id_seq;
