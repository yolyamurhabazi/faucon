-- +goose Up
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE SCHEMA IF NOT EXISTS identity;
CREATE SCHEMA IF NOT EXISTS research;

COMMENT ON SCHEMA research IS
    'Scientific repository, public catalogue and editorial history.';

-- This table is deliberately limited to stable identity references. G4 will
-- enrich the same accounts instead of creating a second user identity.
CREATE TABLE identity.accounts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    display_name text NOT NULL,
    status text NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'pending', 'inactive', 'deleted')),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamptz
);

CREATE TABLE research.subjects (
    id uuid PRIMARY KEY,
    legacy_id bigint NOT NULL UNIQUE,
    parent_id uuid REFERENCES research.subjects(id) ON DELETE SET NULL,
    slug text NOT NULL UNIQUE,
    synonyms jsonb,
    active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT subjects_synonyms_is_array
        CHECK (synonyms IS NULL OR jsonb_typeof(synonyms) = 'array')
);

CREATE INDEX subjects_active_parent_idx
    ON research.subjects (active, parent_id);

CREATE TABLE research.subject_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    subject_id uuid NOT NULL REFERENCES research.subjects(id) ON DELETE CASCADE,
    locale varchar(12) NOT NULL,
    title text NOT NULL,
    description text,
    UNIQUE (subject_id, locale)
);

CREATE INDEX subject_translations_title_trgm_idx
    ON research.subject_translations USING gin (title gin_trgm_ops);

CREATE TABLE research.records (
    id uuid PRIMARY KEY,
    legacy_id bigint NOT NULL UNIQUE,
    owner_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    slug text NOT NULL UNIQUE,
    type varchar(40) NOT NULL CHECK (type IN (
        'journal_article', 'preprint', 'book', 'book_chapter', 'thesis',
        'conference_paper', 'report', 'dataset'
    )),
    language varchar(12) NOT NULL DEFAULT 'en',
    status varchar(30) NOT NULL DEFAULT 'draft' CHECK (status IN (
        'draft', 'submitted', 'changes_requested', 'published', 'rejected',
        'withdrawn', 'retracted'
    )),
    publication_claim varchar(40) NOT NULL DEFAULT 'community_deposit'
        CHECK (publication_claim IN (
            'community_deposit', 'external_publication', 'peer_reviewed',
            'corrected', 'withdrawn', 'retracted'
        )),
    access_level varchar(20) NOT NULL DEFAULT 'public'
        CHECK (access_level IN ('public', 'authenticated', 'embargo', 'private')),
    rights_confirmed boolean NOT NULL DEFAULT false,
    license_code varchar(40),
    license_url text,
    publication_date date,
    submitted_at timestamptz,
    published_at timestamptz,
    embargo_until timestamptz,
    journal_title text,
    volume varchar(40),
    issue varchar(40),
    page_range varchar(60),
    publisher text,
    edition varchar(60),
    institution text,
    degree text,
    conference_name text,
    country char(2),
    external_url text,
    metadata jsonb,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    deleted_at timestamptz,
    CONSTRAINT records_metadata_is_object
        CHECK (metadata IS NULL OR jsonb_typeof(metadata) = 'object')
);

CREATE INDEX records_catalog_idx
    ON research.records (status, access_level, published_at DESC)
    WHERE deleted_at IS NULL;
CREATE INDEX records_facets_idx
    ON research.records (type, language, publication_date DESC)
    WHERE deleted_at IS NULL;
CREATE INDEX records_owner_status_idx
    ON research.records (owner_id, status)
    WHERE deleted_at IS NULL;
CREATE INDEX records_embargo_idx
    ON research.records (status, embargo_until)
    WHERE deleted_at IS NULL;

CREATE TABLE research.record_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    record_id uuid NOT NULL REFERENCES research.records(id) ON DELETE CASCADE,
    locale varchar(12) NOT NULL,
    title text NOT NULL,
    abstract text,
    description text,
    methodology text,
    results text,
    limitations text,
    context text,
    search_document tsvector GENERATED ALWAYS AS (
        to_tsvector('simple',
            coalesce(title, '') || ' ' || coalesce(abstract, '') || ' ' ||
            coalesce(description, '') || ' ' || coalesce(methodology, '') || ' ' ||
            coalesce(results, '') || ' ' || coalesce(limitations, '') || ' ' ||
            coalesce(context, '')
        )
    ) STORED,
    UNIQUE (record_id, locale)
);

CREATE INDEX record_translations_search_idx
    ON research.record_translations USING gin (search_document);
CREATE INDEX record_translations_title_trgm_idx
    ON research.record_translations USING gin (title gin_trgm_ops);

CREATE TABLE research.record_subjects (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    record_id uuid NOT NULL REFERENCES research.records(id) ON DELETE CASCADE,
    subject_id uuid NOT NULL REFERENCES research.subjects(id) ON DELETE CASCADE,
    is_primary boolean NOT NULL DEFAULT false,
    UNIQUE (record_id, subject_id)
);

CREATE INDEX record_subjects_subject_primary_idx
    ON research.record_subjects (subject_id, is_primary);

CREATE TABLE research.keywords (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    record_id uuid NOT NULL REFERENCES research.records(id) ON DELETE CASCADE,
    keyword text NOT NULL,
    normalized_keyword text NOT NULL,
    locale varchar(12),
    UNIQUE (record_id, normalized_keyword)
);

CREATE INDEX keywords_normalized_idx ON research.keywords (normalized_keyword);
CREATE INDEX keywords_keyword_trgm_idx
    ON research.keywords USING gin (keyword gin_trgm_ops);

CREATE TABLE research.contributors (
    id uuid PRIMARY KEY,
    legacy_id bigint NOT NULL UNIQUE,
    record_id uuid NOT NULL REFERENCES research.records(id) ON DELETE CASCADE,
    account_id uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    position integer NOT NULL DEFAULT 1 CHECK (position > 0),
    role varchar(40) NOT NULL DEFAULT 'author',
    given_name text,
    family_name text,
    display_name text NOT NULL,
    orcid varchar(32),
    orcid_verified boolean NOT NULL DEFAULT false,
    is_corresponding boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL
);

CREATE INDEX contributors_record_order_idx
    ON research.contributors (record_id, position);
CREATE INDEX contributors_orcid_idx ON research.contributors (orcid);
CREATE INDEX contributors_display_name_trgm_idx
    ON research.contributors USING gin (display_name gin_trgm_ops);

CREATE TABLE research.affiliations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    contributor_id uuid NOT NULL REFERENCES research.contributors(id) ON DELETE CASCADE,
    name text NOT NULL,
    department text,
    country char(2),
    ror_id varchar(64),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL
);

CREATE INDEX affiliations_name_country_idx ON research.affiliations (name, country);
CREATE INDEX affiliations_ror_idx ON research.affiliations (ror_id);
CREATE INDEX affiliations_name_trgm_idx
    ON research.affiliations USING gin (name gin_trgm_ops);

CREATE TABLE research.identifiers (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    record_id uuid NOT NULL REFERENCES research.records(id) ON DELETE CASCADE,
    scheme varchar(24) NOT NULL,
    value text NOT NULL,
    normalized_value text NOT NULL,
    verified boolean NOT NULL DEFAULT false,
    resolver_url text,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    UNIQUE (scheme, normalized_value)
);

CREATE INDEX identifiers_record_idx ON research.identifiers (record_id);

CREATE TABLE research.versions (
    id uuid PRIMARY KEY,
    legacy_id bigint NOT NULL UNIQUE,
    record_id uuid NOT NULL REFERENCES research.records(id) ON DELETE CASCADE,
    version_number integer NOT NULL DEFAULT 1 CHECK (version_number > 0),
    created_by uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    status varchar(20) NOT NULL DEFAULT 'current',
    change_summary text,
    metadata_snapshot jsonb,
    published_at timestamptz,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    UNIQUE (record_id, version_number),
    CONSTRAINT versions_metadata_snapshot_is_object
        CHECK (metadata_snapshot IS NULL OR jsonb_typeof(metadata_snapshot) = 'object')
);

CREATE UNIQUE INDEX versions_one_current_per_record_idx
    ON research.versions (record_id) WHERE status = 'current';

CREATE TABLE research.files (
    id uuid PRIMARY KEY,
    legacy_id bigint NOT NULL UNIQUE,
    version_id uuid NOT NULL REFERENCES research.versions(id) ON DELETE CASCADE,
    role varchar(24) NOT NULL DEFAULT 'primary',
    storage_disk varchar(40) NOT NULL DEFAULT 'local',
    storage_path text NOT NULL,
    original_name text NOT NULL,
    mime_type varchar(100) NOT NULL,
    extension varchar(12),
    size_bytes bigint NOT NULL CHECK (size_bytes >= 0),
    checksum_sha256 char(64) NOT NULL,
    access_level varchar(20) NOT NULL DEFAULT 'inherit'
        CHECK (access_level IN ('inherit', 'public', 'authenticated', 'embargo', 'private')),
    embargo_until timestamptz,
    virus_scan_status varchar(24) NOT NULL DEFAULT 'pending',
    scan_message text,
    page_count integer CHECK (page_count IS NULL OR page_count >= 0),
    extracted_text_path text,
    download_count bigint NOT NULL DEFAULT 0 CHECK (download_count >= 0),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    deleted_at timestamptz
);

CREATE INDEX files_version_role_idx ON research.files (version_id, role)
    WHERE deleted_at IS NULL;
CREATE INDEX files_checksum_idx ON research.files (checksum_sha256);
CREATE INDEX files_access_idx ON research.files (access_level, embargo_until)
    WHERE deleted_at IS NULL;

CREATE TABLE research.relations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    record_id uuid NOT NULL REFERENCES research.records(id) ON DELETE CASCADE,
    related_record_id uuid REFERENCES research.records(id) ON DELETE SET NULL,
    relation_type varchar(40) NOT NULL,
    external_identifier text,
    external_url text,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL
);

CREATE INDEX relations_type_idx ON research.relations (record_id, relation_type);

CREATE TABLE research.bibliographic_references (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    record_id uuid NOT NULL REFERENCES research.records(id) ON DELETE CASCADE,
    cited_record_id uuid REFERENCES research.records(id) ON DELETE SET NULL,
    position integer NOT NULL DEFAULT 1 CHECK (position > 0),
    doi text,
    title text,
    raw_citation text NOT NULL,
    authors jsonb,
    publication_year integer CHECK (publication_year IS NULL OR publication_year BETWEEN 1000 AND 9999),
    url text,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT references_authors_is_array
        CHECK (authors IS NULL OR jsonb_typeof(authors) = 'array')
);

CREATE INDEX references_order_idx
    ON research.bibliographic_references (record_id, position);
CREATE INDEX references_doi_idx ON research.bibliographic_references (doi);

CREATE TABLE research.editorial_decisions (
    id uuid PRIMARY KEY,
    legacy_id bigint NOT NULL UNIQUE,
    record_id uuid NOT NULL REFERENCES research.records(id) ON DELETE CASCADE,
    actor_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    decision varchar(32) NOT NULL,
    reason text,
    metadata jsonb,
    created_at timestamptz NOT NULL,
    CONSTRAINT decisions_metadata_is_object
        CHECK (metadata IS NULL OR jsonb_typeof(metadata) = 'object')
);

CREATE INDEX decisions_history_idx
    ON research.editorial_decisions (record_id, created_at DESC);

CREATE TABLE research.metric_events (
    id uuid PRIMARY KEY,
    legacy_id bigint NOT NULL UNIQUE,
    record_id uuid NOT NULL REFERENCES research.records(id) ON DELETE CASCADE,
    file_id uuid REFERENCES research.files(id) ON DELETE SET NULL,
    account_id uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    event_type varchar(32) NOT NULL,
    visitor_hash char(64),
    session_hash char(64),
    metadata jsonb,
    occurred_at timestamptz NOT NULL,
    CONSTRAINT metric_events_metadata_is_object
        CHECK (metadata IS NULL OR jsonb_typeof(metadata) = 'object')
);

CREATE INDEX metric_events_record_type_idx
    ON research.metric_events (record_id, event_type, occurred_at DESC);
CREATE INDEX metric_events_unique_idx
    ON research.metric_events (visitor_hash, event_type, occurred_at DESC);

CREATE TABLE research.metric_aggregates (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    record_id uuid NOT NULL REFERENCES research.records(id) ON DELETE CASCADE,
    metric_date date NOT NULL,
    metric_type varchar(32) NOT NULL,
    total_count bigint NOT NULL DEFAULT 0 CHECK (total_count >= 0),
    unique_count bigint NOT NULL DEFAULT 0 CHECK (unique_count >= 0),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    UNIQUE (record_id, metric_date, metric_type)
);

CREATE TABLE research.saved_searches (
    id uuid PRIMARY KEY,
    legacy_id bigint NOT NULL UNIQUE,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE CASCADE,
    name text NOT NULL,
    filters jsonb NOT NULL,
    alerts_enabled boolean NOT NULL DEFAULT false,
    last_notified_at timestamptz,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT saved_search_filters_is_object CHECK (jsonb_typeof(filters) = 'object')
);

CREATE TABLE research.recordables (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    record_id uuid NOT NULL REFERENCES research.records(id) ON DELETE CASCADE,
    recordable_type text NOT NULL,
    recordable_legacy_id bigint NOT NULL,
    relation_role varchar(32) NOT NULL DEFAULT 'reference',
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    UNIQUE (record_id, recordable_type, recordable_legacy_id)
);

CREATE TABLE research.record_skills (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint NOT NULL UNIQUE,
    record_id uuid NOT NULL REFERENCES research.records(id) ON DELETE CASCADE,
    skill_legacy_id bigint NOT NULL,
    relation_type varchar(24) NOT NULL DEFAULT 'demonstrates',
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    UNIQUE (record_id, skill_legacy_id)
);

-- +goose Down
DROP SCHEMA IF EXISTS research CASCADE;
DROP TABLE IF EXISTS identity.accounts;
DROP SCHEMA IF EXISTS identity;
