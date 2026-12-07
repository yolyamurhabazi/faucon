-- +goose Up
CREATE TABLE professional.startups (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    owner_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    slug varchar(160) NOT NULL UNIQUE,
    name varchar(160) NOT NULL,
    tagline varchar(255),
    pitch text,
    sector varchar(120),
    stage varchar(16) NOT NULL DEFAULT 'idea',
    country char(2),
    website text,
    logo_path text,
    cover_path text,
    pitch_deck_path text,
    pitch_visibility varchar(16) NOT NULL DEFAULT 'private',
    traction jsonb NOT NULL DEFAULT '{}'::jsonb,
    status varchar(16) NOT NULL DEFAULT 'draft',
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamptz,
    CONSTRAINT professional_startup_slug_not_blank CHECK (btrim(slug) <> ''),
    CONSTRAINT professional_startup_name_not_blank CHECK (btrim(name) <> ''),
    CONSTRAINT professional_startup_stage_valid CHECK (stage IN ('idea','prototype','mvp','early','growth','scale')),
    CONSTRAINT professional_startup_country_upper CHECK (country IS NULL OR country=upper(country)),
    CONSTRAINT professional_startup_pitch_visibility_valid CHECK (pitch_visibility IN ('public','members','private')),
    CONSTRAINT professional_startup_traction_object CHECK (jsonb_typeof(traction)='object'),
    CONSTRAINT professional_startup_status_valid CHECK (status IN ('draft','published','pending','suspended'))
);

CREATE INDEX professional_startups_public_updated_idx
    ON professional.startups (updated_at DESC,id) WHERE status='published' AND deleted_at IS NULL;
CREATE INDEX professional_startups_public_facets_idx
    ON professional.startups (sector,stage,country,updated_at DESC) WHERE status='published' AND deleted_at IS NULL;
CREATE INDEX professional_startups_name_trgm_idx
    ON professional.startups USING gin (name gin_trgm_ops) WHERE status='published' AND deleted_at IS NULL;
CREATE INDEX professional_startups_pitch_trgm_idx
    ON professional.startups USING gin (pitch gin_trgm_ops) WHERE status='published' AND deleted_at IS NULL;

CREATE TABLE professional.startup_members (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    startup_id uuid NOT NULL REFERENCES professional.startups(id) ON DELETE CASCADE,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    role varchar(16) NOT NULL DEFAULT 'member',
    title varchar(120),
    status varchar(16) NOT NULL DEFAULT 'invited',
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (startup_id,account_id),
    CONSTRAINT professional_startup_member_role_valid CHECK (role IN ('owner','admin','editor','recruiter','finance','member')),
    CONSTRAINT professional_startup_member_status_valid CHECK (status IN ('invited','active','declined'))
);

CREATE INDEX professional_startup_members_active_idx
    ON professional.startup_members (startup_id,role,account_id) WHERE status='active';

CREATE TABLE professional.startup_milestones (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    startup_id uuid NOT NULL REFERENCES professional.startups(id) ON DELETE CASCADE,
    title varchar(160) NOT NULL,
    description text,
    target_date date,
    completed_at date,
    status varchar(16) NOT NULL DEFAULT 'planned',
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT professional_startup_milestone_title_not_blank CHECK (btrim(title) <> ''),
    CONSTRAINT professional_startup_milestone_status_valid CHECK (status IN ('planned','in_progress','completed','blocked'))
);

CREATE INDEX professional_startup_milestones_startup_idx
    ON professional.startup_milestones (startup_id,target_date,id);

CREATE TABLE professional.projects (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    owner_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    startup_id uuid REFERENCES professional.startups(id) ON DELETE SET NULL,
    legacy_projectable_type text,
    legacy_projectable_id bigint,
    slug varchar(160) NOT NULL UNIQUE,
    title varchar(160) NOT NULL,
    summary varchar(600),
    description text,
    cover_path text,
    demo_url text,
    repository_url text,
    visibility varchar(16) NOT NULL DEFAULT 'public',
    status varchar(16) NOT NULL DEFAULT 'draft',
    looking_for_collaborators boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamptz,
    CONSTRAINT professional_project_slug_not_blank CHECK (btrim(slug) <> ''),
    CONSTRAINT professional_project_title_not_blank CHECK (btrim(title) <> ''),
    CONSTRAINT professional_project_visibility_valid CHECK (visibility IN ('public','connections','members','private')),
    CONSTRAINT professional_project_status_valid CHECK (status IN ('draft','published','archived'))
);

CREATE INDEX professional_projects_public_updated_idx
    ON professional.projects (updated_at DESC,id) WHERE status='published' AND visibility='public' AND deleted_at IS NULL;
CREATE INDEX professional_projects_public_owner_idx
    ON professional.projects (owner_id,updated_at DESC) WHERE status='published' AND visibility='public' AND deleted_at IS NULL;
CREATE INDEX professional_projects_public_startup_idx
    ON professional.projects (startup_id,updated_at DESC) WHERE status='published' AND visibility='public' AND deleted_at IS NULL;
CREATE INDEX professional_projects_title_trgm_idx
    ON professional.projects USING gin (title gin_trgm_ops) WHERE status='published' AND visibility='public' AND deleted_at IS NULL;
CREATE INDEX professional_projects_description_trgm_idx
    ON professional.projects USING gin (description gin_trgm_ops) WHERE status='published' AND visibility='public' AND deleted_at IS NULL;

CREATE TABLE professional.project_members (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    project_id uuid NOT NULL REFERENCES professional.projects(id) ON DELETE CASCADE,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    role varchar(120) NOT NULL DEFAULT 'member',
    status varchar(16) NOT NULL DEFAULT 'invited',
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (project_id,account_id),
    CONSTRAINT professional_project_member_status_valid CHECK (status IN ('invited','active','declined'))
);

CREATE TABLE professional.project_media (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    project_id uuid NOT NULL REFERENCES professional.projects(id) ON DELETE CASCADE,
    media_type varchar(16) NOT NULL DEFAULT 'image',
    url text NOT NULL,
    title text,
    display_order integer NOT NULL DEFAULT 0 CHECK (display_order >= 0),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT professional_project_media_type_valid CHECK (media_type IN ('image','video','document','link')),
    CONSTRAINT professional_project_media_url_not_blank CHECK (btrim(url) <> '')
);

CREATE INDEX professional_project_media_project_idx
    ON professional.project_media (project_id,display_order,id);

CREATE TABLE professional.project_skills (
    project_id uuid NOT NULL REFERENCES professional.projects(id) ON DELETE CASCADE,
    skill_id uuid NOT NULL REFERENCES professional.skills(id) ON DELETE RESTRICT,
    importance varchar(16) NOT NULL DEFAULT 'related',
    target_level smallint NOT NULL DEFAULT 1 CHECK (target_level BETWEEN 1 AND 4),
    weight smallint NOT NULL DEFAULT 1 CHECK (weight BETWEEN 1 AND 5),
    PRIMARY KEY (project_id,skill_id),
    CONSTRAINT professional_project_skill_importance_valid CHECK (importance IN ('required','preferred','related'))
);

CREATE INDEX professional_project_skills_directory_idx ON professional.project_skills (skill_id,project_id);

REVOKE ALL ON ALL TABLES IN SCHEMA professional FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS professional.project_skills;
DROP TABLE IF EXISTS professional.project_media;
DROP TABLE IF EXISTS professional.project_members;
DROP TABLE IF EXISTS professional.projects;
DROP TABLE IF EXISTS professional.startup_milestones;
DROP TABLE IF EXISTS professional.startup_members;
DROP TABLE IF EXISTS professional.startups;
