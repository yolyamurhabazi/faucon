-- +goose Up
CREATE SCHEMA IF NOT EXISTS professional;

COMMENT ON SCHEMA professional IS
    'Professional identities, portable skills and evidence-backed portfolios.';

CREATE TABLE professional.skill_categories (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    parent_id uuid REFERENCES professional.skill_categories(id) ON DELETE SET NULL,
    slug varchar(120) NOT NULL UNIQUE,
    active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT professional_skill_category_slug_not_blank CHECK (btrim(slug) <> '')
);

CREATE TABLE professional.skill_category_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    category_id uuid NOT NULL REFERENCES professional.skill_categories(id) ON DELETE CASCADE,
    locale varchar(12) NOT NULL,
    title text NOT NULL,
    UNIQUE (category_id, locale),
    CONSTRAINT professional_skill_category_translation_not_blank CHECK (btrim(locale) <> '' AND btrim(title) <> '')
);

CREATE TABLE professional.skills (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    category_id uuid REFERENCES professional.skill_categories(id) ON DELETE SET NULL,
    slug varchar(140) NOT NULL UNIQUE,
    synonyms jsonb NOT NULL DEFAULT '[]'::jsonb,
    active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT professional_skill_slug_not_blank CHECK (btrim(slug) <> ''),
    CONSTRAINT professional_skill_synonyms_array CHECK (jsonb_typeof(synonyms) = 'array')
);

CREATE TABLE professional.skill_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    skill_id uuid NOT NULL REFERENCES professional.skills(id) ON DELETE CASCADE,
    locale varchar(12) NOT NULL,
    title text NOT NULL,
    description text,
    UNIQUE (skill_id, locale),
    CONSTRAINT professional_skill_translation_not_blank CHECK (btrim(locale) <> '' AND btrim(title) <> '')
);

CREATE INDEX professional_skill_translations_title_trgm_idx
    ON professional.skill_translations USING gin (title gin_trgm_ops);

CREATE TABLE professional.profiles (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    account_id uuid NOT NULL UNIQUE REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    slug varchar(120) NOT NULL UNIQUE,
    professional_title text,
    summary text,
    availability varchar(24) NOT NULL DEFAULT 'unavailable',
    location text,
    preferred_work_arrangement varchar(16),
    preferred_currency char(3),
    section_order jsonb NOT NULL DEFAULT '[]'::jsonb,
    privacy jsonb NOT NULL DEFAULT '{}'::jsonb,
    is_public boolean NOT NULL DEFAULT true,
    analytics_consent boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamptz,
    CONSTRAINT professional_profile_slug_not_blank CHECK (btrim(slug) <> ''),
    CONSTRAINT professional_profile_availability_valid CHECK (availability IN ('unavailable','open_to_work','open_to_freelance','open_to_both')),
    CONSTRAINT professional_profile_work_arrangement_valid CHECK (preferred_work_arrangement IS NULL OR preferred_work_arrangement IN ('on_site','remote','hybrid')),
    CONSTRAINT professional_profile_currency_upper CHECK (preferred_currency IS NULL OR preferred_currency = upper(preferred_currency)),
    CONSTRAINT professional_profile_section_order_array CHECK (jsonb_typeof(section_order) = 'array'),
    CONSTRAINT professional_profile_privacy_object CHECK (jsonb_typeof(privacy) = 'object')
);

CREATE INDEX professional_profiles_public_updated_idx
    ON professional.profiles (updated_at DESC, id) WHERE is_public AND deleted_at IS NULL;
CREATE INDEX professional_profiles_public_availability_idx
    ON professional.profiles (availability, updated_at DESC, id) WHERE is_public AND deleted_at IS NULL;
CREATE INDEX professional_profiles_title_trgm_idx
    ON professional.profiles USING gin (professional_title gin_trgm_ops) WHERE is_public AND deleted_at IS NULL;
CREATE INDEX professional_profiles_summary_trgm_idx
    ON professional.profiles USING gin (summary gin_trgm_ops) WHERE is_public AND deleted_at IS NULL;
CREATE INDEX professional_profiles_location_trgm_idx
    ON professional.profiles USING gin (location gin_trgm_ops) WHERE is_public AND deleted_at IS NULL;

CREATE TABLE professional.user_skills (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    skill_id uuid NOT NULL REFERENCES professional.skills(id) ON DELETE RESTRICT,
    level smallint NOT NULL DEFAULT 1 CHECK (level BETWEEN 1 AND 4),
    progress smallint NOT NULL DEFAULT 0 CHECK (progress BETWEEN 0 AND 100),
    status varchar(20) NOT NULL DEFAULT 'declared',
    is_visible boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (account_id, skill_id),
    CONSTRAINT professional_user_skill_status_valid CHECK (status IN ('declared','learning','acquired','assessed','demonstrated','endorsed','verified'))
);

CREATE INDEX professional_user_skills_visible_idx
    ON professional.user_skills (account_id, status, level DESC) WHERE is_visible;
CREATE INDEX professional_user_skills_directory_idx
    ON professional.user_skills (skill_id, account_id) WHERE is_visible;

CREATE TABLE professional.skill_evidences (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    skill_id uuid NOT NULL REFERENCES professional.skills(id) ON DELETE RESTRICT,
    evidence_type varchar(24) NOT NULL DEFAULT 'declaration',
    source_type text,
    source_legacy_id bigint,
    issuer_account_id uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    level smallint NOT NULL DEFAULT 1 CHECK (level BETWEEN 1 AND 4),
    score smallint CHECK (score IS NULL OR score BETWEEN 0 AND 100),
    metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
    verified_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT professional_skill_evidence_type_valid CHECK (evidence_type IN ('declaration','course','quiz','assignment','certificate','project','endorsement','organization')),
    CONSTRAINT professional_skill_evidence_metadata_object CHECK (jsonb_typeof(metadata) = 'object')
);

CREATE INDEX professional_skill_evidences_account_idx
    ON professional.skill_evidences (account_id, skill_id, created_at DESC);
CREATE INDEX professional_skill_evidences_verified_idx
    ON professional.skill_evidences (account_id, verified_at DESC) WHERE verified_at IS NOT NULL;

CREATE TABLE professional.skill_relations (
    skill_id uuid NOT NULL REFERENCES professional.skills(id) ON DELETE CASCADE,
    related_skill_id uuid NOT NULL REFERENCES professional.skills(id) ON DELETE CASCADE,
    relation_type varchar(16) NOT NULL DEFAULT 'related' CHECK (relation_type IN ('related','parent','prerequisite')),
    PRIMARY KEY (skill_id, related_skill_id, relation_type),
    CONSTRAINT professional_skill_relation_not_self CHECK (skill_id <> related_skill_id)
);

REVOKE ALL ON ALL TABLES IN SCHEMA professional FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS professional.skill_relations;
DROP TABLE IF EXISTS professional.skill_evidences;
DROP TABLE IF EXISTS professional.user_skills;
DROP TABLE IF EXISTS professional.profiles;
DROP TABLE IF EXISTS professional.skill_translations;
DROP TABLE IF EXISTS professional.skills;
DROP TABLE IF EXISTS professional.skill_category_translations;
DROP TABLE IF EXISTS professional.skill_categories;
DROP SCHEMA IF EXISTS professional;
