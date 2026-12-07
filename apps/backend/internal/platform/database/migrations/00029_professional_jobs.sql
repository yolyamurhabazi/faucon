-- +goose Up
CREATE TABLE professional.job_categories (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    parent_id uuid REFERENCES professional.job_categories(id) ON DELETE SET NULL,
    icon_path text,
    display_order integer NOT NULL DEFAULT 0,
    active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE professional.job_category_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    category_id uuid NOT NULL REFERENCES professional.job_categories(id) ON DELETE CASCADE,
    locale varchar(16) NOT NULL,
    title varchar(160) NOT NULL,
    subtitle text,
    UNIQUE(category_id,locale),
    CONSTRAINT professional_job_category_translation_title_not_blank CHECK (btrim(title) <> '')
);

CREATE TABLE professional.job_employment_types (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    icon_path text,
    active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE professional.job_employment_type_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    employment_type_id uuid NOT NULL REFERENCES professional.job_employment_types(id) ON DELETE CASCADE,
    locale varchar(16) NOT NULL,
    title varchar(120) NOT NULL,
    UNIQUE(employment_type_id,locale),
    CONSTRAINT professional_job_employment_type_title_not_blank CHECK (btrim(title) <> '')
);

CREATE TABLE professional.job_experience_levels (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    icon_path text,
    active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE professional.job_experience_level_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    experience_level_id uuid NOT NULL REFERENCES professional.job_experience_levels(id) ON DELETE CASCADE,
    locale varchar(16) NOT NULL,
    title varchar(120) NOT NULL,
    UNIQUE(experience_level_id,locale),
    CONSTRAINT professional_job_experience_level_title_not_blank CHECK (btrim(title) <> '')
);

CREATE TABLE professional.jobs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    creator_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    startup_id uuid REFERENCES professional.startups(id) ON DELETE SET NULL,
    category_id uuid REFERENCES professional.job_categories(id) ON DELETE SET NULL,
    employment_type_id uuid REFERENCES professional.job_employment_types(id) ON DELETE SET NULL,
    experience_level_id uuid REFERENCES professional.job_experience_levels(id) ON DELETE SET NULL,
    slug varchar(180) NOT NULL UNIQUE,
    thumbnail_path text,
    cover_path text,
    icon_path text,
    video_source varchar(32),
    video_path text,
    company_size integer CHECK (company_size IS NULL OR company_size > 0),
    hiring_count integer CHECK (hiring_count IS NULL OR hiring_count > 0),
    hiring_end_at timestamptz,
    is_private boolean NOT NULL DEFAULT false,
    work_arrangement varchar(16) NOT NULL DEFAULT 'on_site',
    payment_type varchar(16) NOT NULL DEFAULT 'negotiable',
    fixed_salary_minor bigint CHECK (fixed_salary_minor IS NULL OR fixed_salary_minor >= 0),
    min_salary_minor bigint CHECK (min_salary_minor IS NULL OR min_salary_minor >= 0),
    max_salary_minor bigint CHECK (max_salary_minor IS NULL OR max_salary_minor >= 0),
    currency char(3),
    payment_period varchar(16) NOT NULL DEFAULT 'month',
    country char(2),
    location text,
    status varchar(16) NOT NULL DEFAULT 'draft',
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamptz,
    CONSTRAINT professional_job_slug_not_blank CHECK (btrim(slug) <> ''),
    CONSTRAINT professional_job_work_arrangement_valid CHECK (work_arrangement IN ('on_site','remote','hybrid')),
    CONSTRAINT professional_job_payment_type_valid CHECK (payment_type IN ('fixed_amount','range','negotiable')),
    CONSTRAINT professional_job_payment_period_valid CHECK (payment_period IN ('hour','day','month','year','project')),
    CONSTRAINT professional_job_status_valid CHECK (status IN ('published','draft','pending','unpublished','cancelled','rejected','closed')),
    CONSTRAINT professional_job_currency_upper CHECK (currency IS NULL OR currency=upper(currency)),
    CONSTRAINT professional_job_country_upper CHECK (country IS NULL OR country=upper(country)),
    CONSTRAINT professional_job_salary_range_valid CHECK (min_salary_minor IS NULL OR max_salary_minor IS NULL OR min_salary_minor <= max_salary_minor)
);

CREATE TABLE professional.job_translations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    job_id uuid NOT NULL REFERENCES professional.jobs(id) ON DELETE CASCADE,
    locale varchar(16) NOT NULL,
    title varchar(200) NOT NULL,
    summary text,
    description text,
    important_notes text,
    seo_description text,
    UNIQUE(job_id,locale),
    CONSTRAINT professional_job_translation_title_not_blank CHECK (btrim(title) <> '')
);

CREATE TABLE professional.job_skills (
    job_id uuid NOT NULL REFERENCES professional.jobs(id) ON DELETE CASCADE,
    skill_id uuid NOT NULL REFERENCES professional.skills(id) ON DELETE RESTRICT,
    importance varchar(16) NOT NULL DEFAULT 'related',
    target_level smallint NOT NULL DEFAULT 1 CHECK (target_level BETWEEN 1 AND 4),
    weight smallint NOT NULL DEFAULT 1 CHECK (weight BETWEEN 1 AND 5),
    PRIMARY KEY(job_id,skill_id),
    CONSTRAINT professional_job_skill_importance_valid CHECK (importance IN ('required','preferred','related'))
);

CREATE TABLE professional.job_recruiters (
    job_id uuid NOT NULL REFERENCES professional.jobs(id) ON DELETE CASCADE,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    role varchar(24) NOT NULL DEFAULT 'collaborator',
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY(job_id,account_id),
    CONSTRAINT professional_job_recruiter_role_valid CHECK (role IN ('owner','manager','collaborator','viewer'))
);

CREATE TABLE professional.job_applications (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    job_id uuid NOT NULL REFERENCES professional.jobs(id) ON DELETE RESTRICT,
    applicant_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    resume_legacy_id bigint,
    cover_letter text,
    status varchar(16) NOT NULL DEFAULT 'received',
    private_notes text,
    submitted_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamptz,
    UNIQUE(job_id,applicant_id),
    CONSTRAINT professional_job_application_status_valid CHECK (status IN ('received','shortlisted','interview','offer','accepted','rejected','withdrawn'))
);

CREATE TABLE professional.job_application_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    application_id uuid NOT NULL REFERENCES professional.job_applications(id) ON DELETE CASCADE,
    actor_id uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    from_status varchar(16),
    to_status varchar(16) NOT NULL,
    note text,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT professional_job_application_event_status_valid CHECK (to_status IN ('received','shortlisted','interview','offer','accepted','rejected','withdrawn'))
);

CREATE TABLE professional.job_interviews (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    application_id uuid NOT NULL REFERENCES professional.job_applications(id) ON DELETE CASCADE,
    scheduled_at timestamptz NOT NULL,
    duration_minutes integer CHECK (duration_minutes IS NULL OR duration_minutes BETWEEN 5 AND 1440),
    location text,
    meeting_url text,
    status varchar(16) NOT NULL DEFAULT 'scheduled',
    notes text,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT professional_job_interview_status_valid CHECK (status IN ('scheduled','completed','cancelled','no_show'))
);

CREATE TABLE professional.job_alerts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE CASCADE,
    title varchar(160) NOT NULL,
    filters jsonb NOT NULL DEFAULT '{}'::jsonb,
    frequency varchar(16) NOT NULL DEFAULT 'daily',
    active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT professional_job_alert_title_not_blank CHECK (btrim(title) <> ''),
    CONSTRAINT professional_job_alert_filters_object CHECK (jsonb_typeof(filters)='object'),
    CONSTRAINT professional_job_alert_frequency_valid CHECK (frequency IN ('instant','daily','weekly'))
);

CREATE INDEX professional_job_categories_active_idx ON professional.job_categories(display_order,id) WHERE active;
CREATE INDEX professional_jobs_public_updated_idx ON professional.jobs(updated_at DESC,id) WHERE status='published' AND NOT is_private AND deleted_at IS NULL;
CREATE INDEX professional_jobs_public_facets_idx ON professional.jobs(category_id,work_arrangement,country,hiring_end_at,updated_at DESC) WHERE status='published' AND NOT is_private AND deleted_at IS NULL;
CREATE INDEX professional_jobs_title_trgm_idx ON professional.job_translations USING gin(title gin_trgm_ops);
CREATE INDEX professional_jobs_summary_trgm_idx ON professional.job_translations USING gin(summary gin_trgm_ops);
CREATE INDEX professional_job_skills_directory_idx ON professional.job_skills(skill_id,job_id);
CREATE INDEX professional_job_applications_applicant_idx ON professional.job_applications(applicant_id,updated_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX professional_job_applications_pipeline_idx ON professional.job_applications(job_id,status,updated_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX professional_job_application_events_timeline_idx ON professional.job_application_events(application_id,created_at,id);
CREATE INDEX professional_job_interviews_schedule_idx ON professional.job_interviews(scheduled_at,status);
CREATE INDEX professional_job_alerts_active_idx ON professional.job_alerts(account_id,frequency) WHERE active;

REVOKE ALL ON ALL TABLES IN SCHEMA professional FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS professional.job_alerts;
DROP TABLE IF EXISTS professional.job_interviews;
DROP TABLE IF EXISTS professional.job_application_events;
DROP TABLE IF EXISTS professional.job_applications;
DROP TABLE IF EXISTS professional.job_recruiters;
DROP TABLE IF EXISTS professional.job_skills;
DROP TABLE IF EXISTS professional.job_translations;
DROP TABLE IF EXISTS professional.jobs;
DROP TABLE IF EXISTS professional.job_experience_level_translations;
DROP TABLE IF EXISTS professional.job_experience_levels;
DROP TABLE IF EXISTS professional.job_employment_type_translations;
DROP TABLE IF EXISTS professional.job_employment_types;
DROP TABLE IF EXISTS professional.job_category_translations;
DROP TABLE IF EXISTS professional.job_categories;
