-- +goose Up
CREATE TABLE identity.instructor_registration_packages (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    audience varchar(24) NOT NULL CHECK (audience IN ('instructors','organizations')),
    duration_days integer NOT NULL CHECK (duration_days > 0),
    price_minor bigint NOT NULL DEFAULT 0 CHECK (price_minor >= 0),
    currency char(3) NOT NULL DEFAULT 'USD',
    icon text,
    limits jsonb NOT NULL DEFAULT '{}'::jsonb,
    status varchar(16) NOT NULL DEFAULT 'disabled' CHECK (status IN ('active','disabled')),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT instructor_registration_packages_currency_upper CHECK (currency=upper(currency)),
    CONSTRAINT instructor_registration_packages_limits_object CHECK (jsonb_typeof(limits)='object')
);

CREATE INDEX instructor_registration_packages_catalog_idx
    ON identity.instructor_registration_packages(audience,status,price_minor,id);

CREATE TABLE identity.instructor_registration_package_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    package_id uuid NOT NULL REFERENCES identity.instructor_registration_packages(id) ON DELETE CASCADE,
    locale varchar(16) NOT NULL,
    title text NOT NULL,
    description text,
    UNIQUE(package_id,locale),
    CONSTRAINT instructor_registration_package_locale_not_blank CHECK (btrim(locale)<>''),
    CONSTRAINT instructor_registration_package_title_not_blank CHECK (btrim(title)<>'')
);

CREATE TABLE identity.instructor_applications (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    requested_role varchar(20) NOT NULL CHECK (requested_role IN ('teacher','organization')),
    description text,
    status varchar(24) NOT NULL DEFAULT 'draft' CHECK (status IN (
        'draft','pending','pending_pay_package','changes_requested','accepted','rejected','withdrawn'
    )),
    registration_package_id uuid REFERENCES identity.instructor_registration_packages(id) ON DELETE RESTRICT,
    submitted_at timestamptz,
    reviewed_at timestamptz,
    reviewer_id uuid REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    review_note text,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(account_id),
    CONSTRAINT instructor_application_submission_consistent CHECK (
        (status IN ('draft','changes_requested') AND submitted_at IS NULL)
        OR (status NOT IN ('draft','changes_requested') AND submitted_at IS NOT NULL)
    )
);

CREATE INDEX instructor_applications_moderation_idx
    ON identity.instructor_applications(status,submitted_at,id)
    WHERE status IN ('pending','pending_pay_package');

CREATE TABLE identity.instructor_application_occupations (
    application_id uuid NOT NULL REFERENCES identity.instructor_applications(id) ON DELETE CASCADE,
    category_id uuid NOT NULL REFERENCES learning.categories(id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY(application_id,category_id)
);

CREATE INDEX instructor_application_occupations_category_idx
    ON identity.instructor_application_occupations(category_id,application_id);

CREATE TABLE identity.instructor_application_files (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    application_id uuid NOT NULL REFERENCES identity.instructor_applications(id) ON DELETE CASCADE,
    purpose varchar(24) NOT NULL CHECK (purpose IN ('identity_scan','certificate')),
    storage_disk varchar(32) NOT NULL DEFAULT 'instructor_private',
    storage_path text NOT NULL,
    original_name text NOT NULL,
    mime_type varchar(120) NOT NULL,
    extension varchar(12) NOT NULL,
    size_bytes bigint NOT NULL CHECK (size_bytes > 0),
    checksum_sha256 char(64) NOT NULL,
    scan_status varchar(24) NOT NULL DEFAULT 'not_configured' CHECK (scan_status IN (
        'not_configured','pending','clean','infected','failed'
    )),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamptz,
    CONSTRAINT instructor_application_file_path_not_blank CHECK (btrim(storage_path)<>''),
    CONSTRAINT instructor_application_file_name_not_blank CHECK (btrim(original_name)<>'')
);

CREATE UNIQUE INDEX instructor_application_files_active_purpose_idx
    ON identity.instructor_application_files(application_id,purpose)
    WHERE deleted_at IS NULL;

CREATE INDEX instructor_application_files_application_idx
    ON identity.instructor_application_files(application_id,created_at,id)
    WHERE deleted_at IS NULL;

COMMENT ON TABLE identity.instructor_application_files IS
    'Private identity and qualification documents. Storage paths are server-only and never exposed by API responses.';

REVOKE ALL ON identity.instructor_registration_packages FROM PUBLIC;
REVOKE ALL ON identity.instructor_registration_package_translations FROM PUBLIC;
REVOKE ALL ON identity.instructor_applications FROM PUBLIC;
REVOKE ALL ON identity.instructor_application_occupations FROM PUBLIC;
REVOKE ALL ON identity.instructor_application_files FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS identity.instructor_application_files;
DROP TABLE IF EXISTS identity.instructor_application_occupations;
DROP TABLE IF EXISTS identity.instructor_applications;
DROP TABLE IF EXISTS identity.instructor_registration_package_translations;
DROP TABLE IF EXISTS identity.instructor_registration_packages;
