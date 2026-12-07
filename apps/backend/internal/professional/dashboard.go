package professional

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

const dashboardPermission = "panel_professional"

type DashboardRepository interface {
	LoadDashboard(context.Context, string, string) (Dashboard, error)
}

type Dashboard struct {
	Account          DashboardAccount         `json:"account"`
	Profile          DashboardProfile         `json:"profile"`
	Counts           DashboardCounts          `json:"counts"`
	PendingActions   DashboardPendingActions  `json:"pending_actions"`
	ApplicationStats []DashboardStatusCount   `json:"application_stats"`
	Skills           []DashboardSkill         `json:"skills"`
	Projects         []DashboardProject       `json:"projects"`
	JobSuggestions   []DashboardJobSuggestion `json:"job_suggestions"`
}

type DashboardAccount struct {
	PublicID        string `json:"public_id"`
	DisplayName     string `json:"display_name"`
	Avatar          string `json:"avatar,omitempty"`
	ContactVerified bool   `json:"contact_verified"`
}

type DashboardProfile struct {
	Exists            bool                      `json:"exists"`
	PublicID          string                    `json:"public_id,omitempty"`
	Slug              string                    `json:"slug,omitempty"`
	URL               string                    `json:"url,omitempty"`
	ProfessionalTitle string                    `json:"professional_title,omitempty"`
	Summary           string                    `json:"summary,omitempty"`
	Availability      string                    `json:"availability"`
	Location          string                    `json:"location,omitempty"`
	Completion        int                       `json:"completion"`
	Checklist         DashboardProfileChecklist `json:"checklist"`
}

type DashboardProfileChecklist struct {
	Profile      bool `json:"profile"`
	Title        bool `json:"title"`
	Summary      bool `json:"summary"`
	Availability bool `json:"availability"`
	Location     bool `json:"location"`
	Skill        bool `json:"skill"`
	Avatar       bool `json:"avatar"`
}

type DashboardCounts struct {
	Skills           int `json:"skills"`
	VerifiedEvidence int `json:"verified_evidence"`
	Certificates     int `json:"certificates"`
	Projects         int `json:"projects"`
	Applications     int `json:"applications"`
	Missions         int `json:"missions"`
	Services         int `json:"services"`
	Contracts        int `json:"contracts"`
	Startups         int `json:"startups"`
	Posts            int `json:"posts"`
	UnreadMessages   int `json:"unread_messages"`
}

type DashboardPendingActions struct {
	ProposalsToReview  int `json:"proposals_to_review"`
	ContractsToAccept  int `json:"contracts_to_accept"`
	MilestonesToReview int `json:"milestones_to_review"`
}

type DashboardStatusCount struct {
	Status string `json:"status"`
	Count  int    `json:"count"`
}

type DashboardSkill struct {
	PublicID      string `json:"public_id"`
	Slug          string `json:"slug"`
	Title         string `json:"title"`
	Level         int    `json:"level"`
	Progress      int    `json:"progress"`
	Status        string `json:"status"`
	EvidenceCount int    `json:"evidence_count"`
	Verified      bool   `json:"verified"`
}

type DashboardProject struct {
	PublicID                string `json:"public_id"`
	Slug                    string `json:"slug"`
	Title                   string `json:"title"`
	Summary                 string `json:"summary,omitempty"`
	Status                  string `json:"status"`
	Visibility              string `json:"visibility"`
	LookingForCollaborators bool   `json:"looking_for_collaborators"`
	URL                     string `json:"url"`
}

type DashboardJobSuggestion struct {
	PublicID        string `json:"public_id"`
	Slug            string `json:"slug"`
	Title           string `json:"title"`
	WorkArrangement string `json:"work_arrangement"`
	Country         string `json:"country,omitempty"`
	SkillScore      int    `json:"skill_score"`
	MatchedSkills   int    `json:"matched_skills"`
	RequiredSkills  int    `json:"required_skills"`
	URL             string `json:"url"`
}

type PostgresDashboardRepository struct {
	pool         *pgxpool.Pool
	publicWebURL string
}

func NewPostgresDashboardRepository(pool *pgxpool.Pool, publicWebURL string) *PostgresDashboardRepository {
	return &PostgresDashboardRepository{pool: pool, publicWebURL: strings.TrimRight(publicWebURL, "/")}
}

func (repository *PostgresDashboardRepository) LoadDashboard(ctx context.Context, accountID, locale string) (Dashboard, error) {
	locale = normalizeLocale(locale)
	dashboard := Dashboard{Skills: []DashboardSkill{}, Projects: []DashboardProject{}, JobSuggestions: []DashboardJobSuggestion{}, ApplicationStats: []DashboardStatusCount{}}
	if err := repository.loadProfileAndCounts(ctx, accountID, &dashboard); err != nil {
		return Dashboard{}, err
	}
	if err := repository.loadSkills(ctx, accountID, locale, &dashboard); err != nil {
		return Dashboard{}, err
	}
	if err := repository.loadProjects(ctx, accountID, &dashboard); err != nil {
		return Dashboard{}, err
	}
	if err := repository.loadApplications(ctx, accountID, &dashboard); err != nil {
		return Dashboard{}, err
	}
	if err := repository.loadJobSuggestions(ctx, accountID, locale, &dashboard); err != nil {
		return Dashboard{}, err
	}
	dashboard.Profile.Checklist = DashboardProfileChecklist{
		Profile: dashboard.Profile.Exists, Title: dashboard.Profile.ProfessionalTitle != "", Summary: dashboard.Profile.Summary != "",
		Availability: dashboard.Profile.Availability != "" && dashboard.Profile.Availability != "unavailable", Location: dashboard.Profile.Location != "",
		Skill: dashboard.Counts.Skills > 0, Avatar: dashboard.Account.Avatar != "",
	}
	checklist := dashboard.Profile.Checklist
	if checklist.Profile {
		dashboard.Profile.Completion += 20
	}
	if checklist.Title {
		dashboard.Profile.Completion += 20
	}
	if checklist.Summary {
		dashboard.Profile.Completion += 15
	}
	if checklist.Availability {
		dashboard.Profile.Completion += 10
	}
	if checklist.Location {
		dashboard.Profile.Completion += 10
	}
	if checklist.Skill {
		dashboard.Profile.Completion += 15
	}
	if checklist.Avatar {
		dashboard.Profile.Completion += 10
	}
	if dashboard.Profile.Slug != "" {
		dashboard.Profile.URL = repository.publicWebURL + "/portfolio/" + url.PathEscape(dashboard.Profile.Slug)
	}
	return dashboard, nil
}

func (repository *PostgresDashboardRepository) loadProfileAndCounts(ctx context.Context, accountID string, dashboard *Dashboard) error {
	err := repository.pool.QueryRow(ctx, `
SELECT account.id::text,account.display_name,COALESCE(account_profile.avatar_path,''),account.contact_verified,
       profile.id IS NOT NULL,COALESCE(profile.id::text,''),COALESCE(profile.slug,''),COALESCE(profile.professional_title,''),
       COALESCE(profile.summary,''),COALESCE(profile.availability,'unavailable'),COALESCE(profile.location,''),
       (SELECT count(*)::int FROM professional.user_skills value WHERE value.account_id=account.id AND value.is_visible),
       (SELECT count(*)::int FROM professional.skill_evidences value WHERE value.account_id=account.id AND value.verified_at IS NOT NULL),
       (SELECT count(*)::int FROM learning.certificates value WHERE value.account_id=account.id AND value.status='active'),
       (SELECT count(*)::int FROM professional.projects value WHERE value.owner_id=account.id AND value.deleted_at IS NULL),
       (SELECT count(*)::int FROM professional.job_applications value WHERE value.applicant_id=account.id AND value.deleted_at IS NULL),
       (SELECT count(*)::int FROM professional.freelance_missions value WHERE value.client_id=account.id AND value.deleted_at IS NULL),
       (SELECT count(*)::int FROM professional.freelance_services value WHERE value.freelancer_id=account.id AND value.deleted_at IS NULL),
       (SELECT count(*)::int FROM professional.freelance_contracts value WHERE (value.client_id=account.id OR value.freelancer_id=account.id) AND value.deleted_at IS NULL),
       (SELECT count(DISTINCT startup.id)::int FROM professional.startups startup LEFT JOIN professional.startup_members member ON member.startup_id=startup.id AND member.status='active' WHERE startup.deleted_at IS NULL AND (startup.owner_id=account.id OR member.account_id=account.id)),
       (SELECT count(*)::int FROM professional.posts value WHERE value.author_id=account.id AND value.deleted_at IS NULL AND value.status='published' AND value.lifecycle_status='published'),
       (SELECT count(*)::int FROM professional.conversation_participants participant JOIN professional.messages message ON message.conversation_id=participant.conversation_id WHERE participant.account_id=account.id AND participant.archived_at IS NULL AND message.deleted_at IS NULL AND message.sender_id IS DISTINCT FROM account.id AND message.created_at>COALESCE(participant.last_read_at,participant.joined_at)),
       (SELECT count(*)::int FROM professional.freelance_proposals proposal JOIN professional.freelance_missions mission ON mission.id=proposal.mission_id WHERE mission.client_id=account.id AND proposal.status IN ('submitted','shortlisted') AND mission.deleted_at IS NULL),
       (SELECT count(*)::int FROM professional.freelance_contracts contract WHERE contract.deleted_at IS NULL AND contract.status='pending_acceptance' AND ((contract.client_id=account.id AND contract.client_accepted_at IS NULL) OR (contract.freelancer_id=account.id AND contract.freelancer_accepted_at IS NULL))),
       (SELECT count(*)::int FROM professional.freelance_milestones milestone JOIN professional.freelance_contracts contract ON contract.id=milestone.contract_id WHERE contract.client_id=account.id AND contract.deleted_at IS NULL AND milestone.status='submitted')
FROM identity.accounts account
LEFT JOIN identity.account_profiles account_profile ON account_profile.account_id=account.id
LEFT JOIN professional.profiles profile ON profile.account_id=account.id AND profile.deleted_at IS NULL
WHERE account.id=$1::uuid AND account.deleted_at IS NULL`, accountID).Scan(
		&dashboard.Account.PublicID, &dashboard.Account.DisplayName, &dashboard.Account.Avatar, &dashboard.Account.ContactVerified,
		&dashboard.Profile.Exists, &dashboard.Profile.PublicID, &dashboard.Profile.Slug, &dashboard.Profile.ProfessionalTitle,
		&dashboard.Profile.Summary, &dashboard.Profile.Availability, &dashboard.Profile.Location,
		&dashboard.Counts.Skills, &dashboard.Counts.VerifiedEvidence, &dashboard.Counts.Certificates, &dashboard.Counts.Projects,
		&dashboard.Counts.Applications, &dashboard.Counts.Missions, &dashboard.Counts.Services, &dashboard.Counts.Contracts,
		&dashboard.Counts.Startups, &dashboard.Counts.Posts, &dashboard.Counts.UnreadMessages,
		&dashboard.PendingActions.ProposalsToReview, &dashboard.PendingActions.ContractsToAccept, &dashboard.PendingActions.MilestonesToReview,
	)
	if err != nil {
		return fmt.Errorf("load professional dashboard summary: %w", err)
	}
	return nil
}

func (repository *PostgresDashboardRepository) loadSkills(ctx context.Context, accountID, locale string, dashboard *Dashboard) error {
	rows, err := repository.pool.Query(ctx, `
SELECT skill.id::text,skill.slug,COALESCE(translation.title,skill.slug),value.level,value.progress,value.status,
       (SELECT count(*)::int FROM professional.skill_evidences evidence WHERE evidence.account_id=value.account_id AND evidence.skill_id=value.skill_id),
       EXISTS(SELECT 1 FROM professional.skill_evidences evidence WHERE evidence.account_id=value.account_id AND evidence.skill_id=value.skill_id AND evidence.verified_at IS NOT NULL)
FROM professional.user_skills value JOIN professional.skills skill ON skill.id=value.skill_id AND skill.active
LEFT JOIN LATERAL (SELECT item.title FROM professional.skill_translations item WHERE item.skill_id=skill.id ORDER BY (item.locale=$2) DESC,(item.locale='en') DESC,item.locale,item.id LIMIT 1) translation ON true
WHERE value.account_id=$1::uuid AND value.is_visible ORDER BY value.progress DESC,value.level DESC,translation.title,skill.slug LIMIT 8`, accountID, locale)
	if err != nil {
		return fmt.Errorf("load dashboard skills: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var skill DashboardSkill
		if err := rows.Scan(&skill.PublicID, &skill.Slug, &skill.Title, &skill.Level, &skill.Progress, &skill.Status, &skill.EvidenceCount, &skill.Verified); err != nil {
			return err
		}
		dashboard.Skills = append(dashboard.Skills, skill)
	}
	return rows.Err()
}

func (repository *PostgresDashboardRepository) loadProjects(ctx context.Context, accountID string, dashboard *Dashboard) error {
	rows, err := repository.pool.Query(ctx, `SELECT id::text,slug,title,COALESCE(summary,''),status,visibility,looking_for_collaborators FROM professional.projects WHERE owner_id=$1::uuid AND deleted_at IS NULL ORDER BY updated_at DESC,id DESC LIMIT 4`, accountID)
	if err != nil {
		return fmt.Errorf("load dashboard projects: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var project DashboardProject
		if err := rows.Scan(&project.PublicID, &project.Slug, &project.Title, &project.Summary, &project.Status, &project.Visibility, &project.LookingForCollaborators); err != nil {
			return err
		}
		project.URL = repository.publicWebURL + "/projects/" + url.PathEscape(project.Slug)
		dashboard.Projects = append(dashboard.Projects, project)
	}
	return rows.Err()
}

func (repository *PostgresDashboardRepository) loadApplications(ctx context.Context, accountID string, dashboard *Dashboard) error {
	rows, err := repository.pool.Query(ctx, `SELECT status,count(*)::int FROM professional.job_applications WHERE applicant_id=$1::uuid AND deleted_at IS NULL GROUP BY status ORDER BY status`, accountID)
	if err != nil {
		return fmt.Errorf("load dashboard applications: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var item DashboardStatusCount
		if err := rows.Scan(&item.Status, &item.Count); err != nil {
			return err
		}
		dashboard.ApplicationStats = append(dashboard.ApplicationStats, item)
	}
	return rows.Err()
}

func (repository *PostgresDashboardRepository) loadJobSuggestions(ctx context.Context, accountID, locale string, dashboard *Dashboard) error {
	rows, err := repository.pool.Query(ctx, `
SELECT job.id::text,job.slug,translation.title,job.work_arrangement,COALESCE(job.country,''),
       CASE WHEN skill_weight.total_weight=0 THEN 0 ELSE round(100*skill_weight.matched_weight/skill_weight.total_weight)::int END,
       skill_weight.matched_skills,skill_weight.required_skills
FROM professional.jobs job
JOIN LATERAL (SELECT item.title FROM professional.job_translations item WHERE item.job_id=job.id ORDER BY (item.locale=$2) DESC,(item.locale='en') DESC,item.locale,item.id LIMIT 1) translation ON true
LEFT JOIN LATERAL (
  SELECT COALESCE(sum((CASE WHEN relation.importance='required' THEN 2 ELSE 1 END)*relation.weight),0)::numeric total_weight,
         COALESCE(sum((CASE WHEN relation.importance='required' THEN 2 ELSE 1 END)*relation.weight*CASE WHEN user_skill.id IS NULL THEN 0 ELSE LEAST(user_skill.level::numeric/relation.target_level,1) END),0)::numeric matched_weight,
         count(*) FILTER(WHERE user_skill.id IS NOT NULL)::int matched_skills,
         count(*) FILTER(WHERE relation.importance='required')::int required_skills
  FROM professional.job_skills relation LEFT JOIN professional.user_skills user_skill ON user_skill.skill_id=relation.skill_id AND user_skill.account_id=$1::uuid AND user_skill.is_visible
  WHERE relation.job_id=job.id
) skill_weight ON true
WHERE job.status='published' AND NOT job.is_private AND job.deleted_at IS NULL AND job.creator_id<>$1::uuid
  AND (job.hiring_end_at IS NULL OR job.hiring_end_at>CURRENT_TIMESTAMP)
  AND NOT EXISTS(SELECT 1 FROM professional.blocks block WHERE (block.blocker_id=$1::uuid AND block.blocked_id=job.creator_id) OR (block.blocker_id=job.creator_id AND block.blocked_id=$1::uuid))
ORDER BY CASE WHEN skill_weight.total_weight=0 THEN 0 ELSE skill_weight.matched_weight/skill_weight.total_weight END DESC,job.updated_at DESC,job.id DESC LIMIT 5`, accountID, locale)
	if err != nil {
		return fmt.Errorf("load dashboard job suggestions: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var job DashboardJobSuggestion
		if err := rows.Scan(&job.PublicID, &job.Slug, &job.Title, &job.WorkArrangement, &job.Country, &job.SkillScore, &job.MatchedSkills, &job.RequiredSkills); err != nil {
			return err
		}
		job.URL = repository.publicWebURL + "/jobs/" + url.PathEscape(job.Slug)
		dashboard.JobSuggestions = append(dashboard.JobSuggestions, job)
	}
	return rows.Err()
}
