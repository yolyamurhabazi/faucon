-- +goose Up
CREATE TABLE professional.impact_goals (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    goal_type varchar(32) NOT NULL,
    title varchar(180) NOT NULL,
    description text,
    target_role varchar(180),
    target_country char(2),
    work_arrangement varchar(16) NOT NULL DEFAULT 'any',
    preferred_language varchar(12) NOT NULL DEFAULT 'fr',
    strategy varchar(24) NOT NULL DEFAULT 'fastest',
    weekly_hours smallint NOT NULL DEFAULT 5,
    budget_minor bigint,
    currency char(3) NOT NULL DEFAULT 'USD',
    target_date date,
    status varchar(16) NOT NULL DEFAULT 'active',
    progress smallint NOT NULL DEFAULT 0,
    constraints jsonb NOT NULL DEFAULT '{}'::jsonb,
    insights_enabled boolean NOT NULL DEFAULT true,
    achieved_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT professional_impact_goal_type_valid CHECK (goal_type IN ('career_job','freelance','promotion','entrepreneurship','research','career_change','other')),
    CONSTRAINT professional_impact_goal_title_not_blank CHECK (btrim(title) <> ''),
    CONSTRAINT professional_impact_goal_arrangement_valid CHECK (work_arrangement IN ('any','on_site','remote','hybrid')),
    CONSTRAINT professional_impact_goal_strategy_valid CHECK (strategy IN ('fastest','affordable','flexible','local_opportunity','remote')),
    CONSTRAINT professional_impact_goal_hours_valid CHECK (weekly_hours BETWEEN 1 AND 80),
    CONSTRAINT professional_impact_goal_budget_valid CHECK (budget_minor IS NULL OR budget_minor >= 0),
    CONSTRAINT professional_impact_goal_currency_upper CHECK (currency = upper(currency)),
    CONSTRAINT professional_impact_goal_status_valid CHECK (status IN ('draft','active','paused','achieved','abandoned')),
    CONSTRAINT professional_impact_goal_progress_valid CHECK (progress BETWEEN 0 AND 100),
    CONSTRAINT professional_impact_goal_constraints_object CHECK (jsonb_typeof(constraints) = 'object')
);

CREATE INDEX professional_impact_goals_account_status_idx
    ON professional.impact_goals(account_id,status,created_at DESC,id DESC);

CREATE TABLE professional.impact_goal_skills (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    goal_id uuid NOT NULL REFERENCES professional.impact_goals(id) ON DELETE CASCADE,
    skill_id uuid NOT NULL REFERENCES professional.skills(id) ON DELETE RESTRICT,
    importance varchar(16) NOT NULL DEFAULT 'required',
    target_level smallint NOT NULL DEFAULT 2,
    source varchar(16) NOT NULL DEFAULT 'manual',
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(goal_id,skill_id),
    CONSTRAINT professional_impact_goal_skill_importance_valid CHECK (importance IN ('required','preferred')),
    CONSTRAINT professional_impact_goal_skill_level_valid CHECK (target_level BETWEEN 1 AND 4),
    CONSTRAINT professional_impact_goal_skill_source_valid CHECK (source IN ('manual','recommended'))
);

CREATE INDEX professional_impact_goal_skills_skill_idx
    ON professional.impact_goal_skills(skill_id,goal_id);

CREATE TABLE professional.impact_paths (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    goal_id uuid NOT NULL REFERENCES professional.impact_goals(id) ON DELETE CASCADE,
    strategy varchar(24) NOT NULL,
    version integer NOT NULL DEFAULT 1,
    status varchar(16) NOT NULL DEFAULT 'active',
    summary text,
    estimated_hours integer NOT NULL DEFAULT 0,
    estimated_cost_minor bigint NOT NULL DEFAULT 0,
    currency char(3) NOT NULL DEFAULT 'USD',
    explanation jsonb NOT NULL DEFAULT '{}'::jsonb,
    generated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(goal_id,version),
    CONSTRAINT professional_impact_path_strategy_valid CHECK (strategy IN ('fastest','affordable','flexible','local_opportunity','remote')),
    CONSTRAINT professional_impact_path_status_valid CHECK (status IN ('active','superseded','completed')),
    CONSTRAINT professional_impact_path_version_valid CHECK (version > 0),
    CONSTRAINT professional_impact_path_hours_valid CHECK (estimated_hours >= 0),
    CONSTRAINT professional_impact_path_cost_valid CHECK (estimated_cost_minor >= 0),
    CONSTRAINT professional_impact_path_currency_upper CHECK (currency = upper(currency)),
    CONSTRAINT professional_impact_path_explanation_object CHECK (jsonb_typeof(explanation) = 'object')
);

CREATE UNIQUE INDEX professional_impact_paths_one_active_idx
    ON professional.impact_paths(goal_id) WHERE status='active';

CREATE TABLE professional.impact_path_steps (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    path_id uuid NOT NULL REFERENCES professional.impact_paths(id) ON DELETE CASCADE,
    position integer NOT NULL,
    step_type varchar(24) NOT NULL,
    related_type text,
    related_legacy_id bigint,
    title varchar(255) NOT NULL,
    description text,
    status varchar(16) NOT NULL DEFAULT 'pending',
    is_required boolean NOT NULL DEFAULT true,
    estimated_hours integer NOT NULL DEFAULT 0,
    estimated_cost_minor bigint NOT NULL DEFAULT 0,
    due_at date,
    completion_evidence_id uuid REFERENCES professional.skill_evidences(id) ON DELETE SET NULL,
    metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
    completed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(path_id,position),
    CONSTRAINT professional_impact_path_step_position_valid CHECK (position > 0),
    CONSTRAINT professional_impact_path_step_type_valid CHECK (step_type IN ('course','skill','evidence','project','job','freelance','startup','research','simulation','challenge','custom')),
    CONSTRAINT professional_impact_path_step_title_not_blank CHECK (btrim(title) <> ''),
    CONSTRAINT professional_impact_path_step_status_valid CHECK (status IN ('pending','in_progress','completed','skipped')),
    CONSTRAINT professional_impact_path_step_hours_valid CHECK (estimated_hours >= 0),
    CONSTRAINT professional_impact_path_step_cost_valid CHECK (estimated_cost_minor >= 0),
    CONSTRAINT professional_impact_path_step_metadata_object CHECK (jsonb_typeof(metadata) = 'object')
);

CREATE INDEX professional_impact_path_steps_path_status_idx
    ON professional.impact_path_steps(path_id,status,position);

CREATE TABLE professional.professional_outcomes (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    legacy_id bigint UNIQUE,
    account_id uuid NOT NULL REFERENCES identity.accounts(id) ON DELETE RESTRICT,
    goal_id uuid REFERENCES professional.impact_goals(id) ON DELETE SET NULL,
    outcome_type varchar(32) NOT NULL,
    title varchar(255) NOT NULL,
    description text,
    source_type text,
    source_legacy_id bigint,
    verification_status varchar(16) NOT NULL DEFAULT 'declared',
    verifier_id uuid REFERENCES identity.accounts(id) ON DELETE SET NULL,
    occurred_at date NOT NULL,
    verified_at timestamptz,
    metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT professional_outcome_type_valid CHECK (outcome_type IN ('skill_demonstrated','project_completed','credential_earned','interview','mission_signed','employment','promotion','research_published','startup_launched','startup_milestone','other')),
    CONSTRAINT professional_outcome_title_not_blank CHECK (btrim(title) <> ''),
    CONSTRAINT professional_outcome_verification_valid CHECK (verification_status IN ('declared','pending','verified','rejected')),
    CONSTRAINT professional_outcome_metadata_object CHECK (jsonb_typeof(metadata) = 'object')
);

CREATE INDEX professional_outcomes_account_status_idx
    ON professional.professional_outcomes(account_id,verification_status,occurred_at DESC,id DESC);
CREATE INDEX professional_outcomes_goal_idx
    ON professional.professional_outcomes(goal_id,occurred_at DESC,id DESC);

REVOKE ALL ON professional.impact_goals, professional.impact_goal_skills,
    professional.impact_paths, professional.impact_path_steps,
    professional.professional_outcomes FROM PUBLIC;

-- +goose Down
DROP TABLE IF EXISTS professional.professional_outcomes;
DROP TABLE IF EXISTS professional.impact_path_steps;
DROP TABLE IF EXISTS professional.impact_paths;
DROP TABLE IF EXISTS professional.impact_goal_skills;
DROP TABLE IF EXISTS professional.impact_goals;
