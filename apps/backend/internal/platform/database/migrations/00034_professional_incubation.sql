-- +goose Up
CREATE TABLE professional.incubation_programs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    organization_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    slug varchar(180) NOT NULL UNIQUE,
    title varchar(160) NOT NULL,
    description text,
    applications_open_at date,
    applications_close_at date,
    starts_at date,
    ends_at date,
    capacity integer CHECK (capacity IS NULL OR capacity BETWEEN 1 AND 10000),
    status varchar(16) NOT NULL DEFAULT 'draft',
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT professional_incubation_program_slug_not_blank CHECK (btrim(slug) <> ''),
    CONSTRAINT professional_incubation_program_title_not_blank CHECK (btrim(title) <> ''),
    CONSTRAINT professional_incubation_program_status_valid CHECK (status IN ('draft','open','active','completed')),
    CONSTRAINT professional_incubation_application_dates_valid CHECK (applications_close_at IS NULL OR applications_open_at IS NULL OR applications_close_at >= applications_open_at),
    CONSTRAINT professional_incubation_program_dates_valid CHECK (ends_at IS NULL OR starts_at IS NULL OR ends_at >= starts_at)
);

CREATE INDEX professional_incubation_programs_status_idx ON professional.incubation_programs (status,applications_close_at,starts_at,id);
CREATE INDEX professional_incubation_programs_organization_idx ON professional.incubation_programs (organization_id,created_at DESC,id);

CREATE TABLE professional.incubation_applications (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    program_id uuid NOT NULL REFERENCES professional.incubation_programs(id) ON DELETE CASCADE,
    startup_id uuid NOT NULL REFERENCES professional.startups(id) ON DELETE CASCADE,
    motivation text,
    status varchar(16) NOT NULL DEFAULT 'submitted',
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (program_id,startup_id),
    CONSTRAINT professional_incubation_application_status_valid CHECK (status IN ('submitted','shortlisted','accepted','rejected','withdrawn'))
);

CREATE INDEX professional_incubation_applications_program_idx ON professional.incubation_applications (program_id,status,created_at,id);
CREATE INDEX professional_incubation_applications_startup_idx ON professional.incubation_applications (startup_id,status,created_at,id);

CREATE TABLE professional.mentorship_sessions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    program_id uuid REFERENCES professional.incubation_programs(id) ON DELETE SET NULL,
    startup_id uuid NOT NULL REFERENCES professional.startups(id) ON DELETE CASCADE,
    mentor_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    created_by uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    scheduled_at timestamptz NOT NULL,
    duration_minutes integer NOT NULL DEFAULT 60 CHECK (duration_minutes BETWEEN 15 AND 480),
    meeting_link text,
    agenda text,
    notes text,
    status varchar(16) NOT NULL DEFAULT 'scheduled',
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT professional_mentorship_status_valid CHECK (status IN ('scheduled','completed','canceled'))
);

CREATE INDEX professional_mentorship_startup_idx ON professional.mentorship_sessions (startup_id,scheduled_at,id);
CREATE INDEX professional_mentorship_mentor_idx ON professional.mentorship_sessions (mentor_id,scheduled_at,id);
CREATE INDEX professional_mentorship_program_idx ON professional.mentorship_sessions (program_id,scheduled_at,id) WHERE program_id IS NOT NULL;

REVOKE ALL ON professional.incubation_programs,professional.incubation_applications,professional.mentorship_sessions FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS professional.mentorship_sessions;
DROP TABLE IF EXISTS professional.incubation_applications;
DROP TABLE IF EXISTS professional.incubation_programs;
