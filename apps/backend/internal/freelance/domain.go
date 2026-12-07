package freelance

import (
	"context"
	"errors"
)

var (
	ErrNotFound            = errors.New("freelance resource not found")
	ErrForbidden           = errors.New("freelance action forbidden")
	ErrInvalidState        = errors.New("freelance resource state invalid")
	ErrIdempotencyConflict = errors.New("freelance idempotency conflict")
)

type Money struct {
	Minor     int64  `json:"minor"`
	Currency  string `json:"currency"`
	Formatted string `json:"formatted"`
}

type Party struct {
	PublicID   string `json:"public_id"`
	Name       string `json:"name"`
	AvatarPath string `json:"avatar_path,omitempty"`
}

type Mission struct {
	PublicID       string `json:"public_id"`
	Slug           string `json:"slug"`
	Title          string `json:"title"`
	Description    string `json:"description"`
	Client         Party  `json:"client"`
	Mine           bool   `json:"mine"`
	BudgetMin      *Money `json:"budget_min,omitempty"`
	BudgetMax      *Money `json:"budget_max,omitempty"`
	BudgetType     string `json:"budget_type"`
	Deadline       string `json:"deadline,omitempty"`
	Visibility     string `json:"visibility"`
	Status         string `json:"status"`
	ProposalsCount int    `json:"proposals_count"`
	CreatedAt      string `json:"created_at"`
}

type ServicePackage struct {
	PublicID     string   `json:"public_id"`
	Tier         string   `json:"tier"`
	Title        string   `json:"title"`
	Description  string   `json:"description,omitempty"`
	Price        Money    `json:"price"`
	DeliveryDays int      `json:"delivery_days"`
	Revisions    int      `json:"revisions"`
	Deliverables []string `json:"deliverables"`
}

type Service struct {
	PublicID    string           `json:"public_id"`
	Slug        string           `json:"slug"`
	Title       string           `json:"title"`
	Description string           `json:"description"`
	CoverPath   string           `json:"cover_path,omitempty"`
	Status      string           `json:"status"`
	Packages    []ServicePackage `json:"packages"`
	CreatedAt   string           `json:"created_at"`
}

type ProposalMission struct {
	PublicID string `json:"public_id"`
	Title    string `json:"title"`
}

type Proposal struct {
	PublicID     string          `json:"public_id"`
	Mission      ProposalMission `json:"mission"`
	Freelancer   *Party          `json:"freelancer,omitempty"`
	Amount       Money           `json:"amount"`
	DeliveryDays int             `json:"delivery_days"`
	CoverLetter  string          `json:"cover_letter"`
	Status       string          `json:"status"`
	CreatedAt    string          `json:"created_at"`
}

type Milestone struct {
	PublicID     string `json:"public_id"`
	Title        string `json:"title"`
	Description  string `json:"description,omitempty"`
	Amount       Money  `json:"amount"`
	DueDate      string `json:"due_date,omitempty"`
	Status       string `json:"status"`
	DeliveryNote string `json:"delivery_note,omitempty"`
	DeliveryURL  string `json:"delivery_url,omitempty"`
	SubmittedAt  string `json:"submitted_at,omitempty"`
	ApprovedAt   string `json:"approved_at,omitempty"`
}

type Contract struct {
	PublicID   string      `json:"public_id"`
	Status     string      `json:"status"`
	Total      Money       `json:"total"`
	Client     Party       `json:"client"`
	Freelancer Party       `json:"freelancer"`
	ViewerRole string      `json:"viewer_role"`
	Subject    string      `json:"subject"`
	Milestones []Milestone `json:"milestones"`
	CreatedAt  string      `json:"created_at"`
}

type PageMeta struct {
	CurrentPage int `json:"current_page"`
	LastPage    int `json:"last_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
}

type Workspace struct {
	Missions          []Mission  `json:"missions"`
	Pagination        PageMeta   `json:"pagination"`
	MyMissions        []Mission  `json:"my_missions"`
	MyServices        []Service  `json:"my_services"`
	MyProposals       []Proposal `json:"my_proposals"`
	ReceivedProposals []Proposal `json:"received_proposals"`
	Contracts         []Contract `json:"contracts"`
}

type MissionCommand struct {
	ActorID, IdempotencyKey, Title, Description, Currency, BudgetType, Deadline, Visibility string
	BudgetMinMinor, BudgetMaxMinor                                                          *int64
}

type ServiceCommand struct {
	ActorID, IdempotencyKey, Title, Description, CoverPath, Tier, PackageTitle, PackageDescription, Currency string
	PriceMinor                                                                                               int64
	DeliveryDays, Revisions                                                                                  int
	Deliverables                                                                                             []string
}

type ProposalCommand struct {
	ActorID, IdempotencyKey, MissionID, CoverLetter string
	AmountMinor                                     int64
	DeliveryDays                                    int
}

type ResourceCommand struct{ ActorID, IdempotencyKey, ResourceID string }

type MilestoneCommand struct {
	ActorID, IdempotencyKey, ContractID, Title, Description, DueDate string
	AmountMinor                                                      int64
}

type SubmitCommand struct{ ActorID, IdempotencyKey, ContractID, MilestoneID, DeliveryNote, DeliveryURL string }
type ReviewCommand struct{ ActorID, IdempotencyKey, ContractID, MilestoneID, Action, Note string }

type MutationResult struct {
	Kind     string `json:"kind"`
	PublicID string `json:"public_id"`
	Status   string `json:"status,omitempty"`
	Reused   bool   `json:"reused"`
}

type Repository interface {
	Workspace(context.Context, string, int, int) (Workspace, error)
	CreateMission(context.Context, MissionCommand) (MutationResult, error)
	CreateService(context.Context, ServiceCommand) (MutationResult, error)
	UpsertProposal(context.Context, ProposalCommand) (MutationResult, error)
	AcceptProposal(context.Context, ResourceCommand) (MutationResult, error)
	AcceptContract(context.Context, ResourceCommand) (MutationResult, error)
	CreateMilestone(context.Context, MilestoneCommand) (MutationResult, error)
	SubmitMilestone(context.Context, SubmitCommand) (MutationResult, error)
	ReviewMilestone(context.Context, ReviewCommand) (MutationResult, error)
}
