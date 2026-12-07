package impact

import (
	"context"
	"errors"
)

var (
	ErrNotFound            = errors.New("impact resource not found")
	ErrIdempotencyConflict = errors.New("impact idempotency conflict")
	ErrInvalidEvidence     = errors.New("impact evidence is invalid")
	ErrLockedPath          = errors.New("impact path is locked")
)

type PageMeta struct {
	CurrentPage int `json:"current_page"`
	LastPage    int `json:"last_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
}

type SkillOption struct {
	PublicID string `json:"public_id"`
	Slug     string `json:"slug"`
	Title    string `json:"title"`
}

type GoalSummary struct {
	PublicID     string `json:"public_id"`
	GoalType     string `json:"goal_type"`
	Title        string `json:"title"`
	TargetRole   string `json:"target_role,omitempty"`
	Strategy     string `json:"strategy"`
	Status       string `json:"status"`
	Progress     int    `json:"progress"`
	PathCount    int    `json:"path_count"`
	OutcomeCount int    `json:"outcome_count"`
	CreatedAt    string `json:"created_at"`
}

type GoalSkill struct {
	PublicID      string `json:"public_id"`
	Slug          string `json:"slug"`
	Title         string `json:"title"`
	Importance    string `json:"importance"`
	CurrentLevel  int    `json:"current_level"`
	TargetLevel   int    `json:"target_level"`
	Gap           int    `json:"gap"`
	Progress      int    `json:"progress_percent"`
	EvidenceCount int    `json:"evidence_count"`
}

type Step struct {
	PublicID           string         `json:"public_id"`
	Position           int            `json:"position"`
	StepType           string         `json:"step_type"`
	Title              string         `json:"title"`
	Description        string         `json:"description,omitempty"`
	Status             string         `json:"status"`
	Required           bool           `json:"is_required"`
	EstimatedHours     int            `json:"estimated_hours"`
	EstimatedCostMinor int64          `json:"estimated_cost_minor"`
	DueAt              string         `json:"due_at,omitempty"`
	EvidencePublicID   string         `json:"evidence_public_id,omitempty"`
	Metadata           map[string]any `json:"metadata"`
	CompletedAt        string         `json:"completed_at,omitempty"`
}

type Path struct {
	PublicID           string         `json:"public_id"`
	Strategy           string         `json:"strategy"`
	Version            int            `json:"version"`
	Status             string         `json:"status"`
	Summary            string         `json:"summary,omitempty"`
	EstimatedHours     int            `json:"estimated_hours"`
	EstimatedCostMinor int64          `json:"estimated_cost_minor"`
	Currency           string         `json:"currency"`
	Explanation        map[string]any `json:"explanation"`
	GeneratedAt        string         `json:"generated_at"`
	Steps              []Step         `json:"steps"`
}

type Outcome struct {
	PublicID           string         `json:"public_id"`
	OutcomeType        string         `json:"outcome_type"`
	Title              string         `json:"title"`
	Description        string         `json:"description,omitempty"`
	VerificationStatus string         `json:"verification_status"`
	OccurredAt         string         `json:"occurred_at"`
	VerifiedAt         string         `json:"verified_at,omitempty"`
	Metadata           map[string]any `json:"metadata"`
	CreatedAt          string         `json:"created_at"`
}

type EvidenceOption struct {
	PublicID     string `json:"public_id"`
	SkillID      string `json:"skill_id"`
	SkillTitle   string `json:"skill_title"`
	EvidenceType string `json:"evidence_type"`
	Verified     bool   `json:"verified"`
}

type Progress struct {
	Score       int                `json:"score"`
	Components  map[string]float64 `json:"components"`
	Weights     map[string]int     `json:"weights"`
	Explanation string             `json:"explanation"`
}

type Goal struct {
	GoalSummary
	Description       string           `json:"description,omitempty"`
	TargetCountry     string           `json:"target_country,omitempty"`
	WorkArrangement   string           `json:"work_arrangement"`
	PreferredLanguage string           `json:"preferred_language"`
	WeeklyHours       int              `json:"weekly_hours"`
	BudgetMinor       *int64           `json:"budget_minor"`
	Currency          string           `json:"currency"`
	TargetDate        string           `json:"target_date,omitempty"`
	Constraints       map[string]any   `json:"constraints"`
	InsightsEnabled   bool             `json:"insights_enabled"`
	Skills            []GoalSkill      `json:"skills"`
	ActivePath        *Path            `json:"active_path,omitempty"`
	Outcomes          []Outcome        `json:"outcomes"`
	EvidenceOptions   []EvidenceOption `json:"evidence_options"`
	ProgressDetail    Progress         `json:"progress_detail"`
}

type Workspace struct {
	Goals        []GoalSummary `json:"goals"`
	SkillCatalog []SkillOption `json:"skill_catalog"`
	Pagination   PageMeta      `json:"pagination"`
}

type CreateGoalCommand struct {
	ActorID, IdempotencyKey, Locale, GoalType, Title, Description, TargetRole, TargetCountry string
	WorkArrangement, PreferredLanguage, Strategy, Currency, TargetDate                       string
	WeeklyHours                                                                              int
	BudgetMinor                                                                              *int64
	SkillIDs                                                                                 []string
	InsightsEnabled                                                                          bool
}

type StepUpdateCommand struct {
	ActorID, IdempotencyKey, PathID, StepID, Status, EvidenceID, Locale string
}

type OutcomeCommand struct {
	ActorID, IdempotencyKey, GoalID, OutcomeType, Title, Description, OccurredAt, Locale string
}

type MutationResult struct {
	Goal   Goal `json:"goal"`
	Reused bool `json:"reused"`
}

type Repository interface {
	LoadWorkspace(context.Context, string, string, int, int) (Workspace, error)
	FindGoal(context.Context, string, string, string) (Goal, error)
	CreateGoal(context.Context, CreateGoalCommand) (MutationResult, error)
	RegeneratePath(context.Context, string, string, string, string) (MutationResult, error)
	UpdateStep(context.Context, StepUpdateCommand) (MutationResult, error)
	AddOutcome(context.Context, OutcomeCommand) (MutationResult, error)
}
