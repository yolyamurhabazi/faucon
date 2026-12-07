package startupworkspace

import (
	"context"
	"errors"
)

const (
	readPermission       = "panel_startups"
	managePermission     = "panel_startups_manage"
	incubationPermission = "panel_startups_incubation"
)

var (
	ErrNotFound            = errors.New("startup not found")
	ErrForbidden           = errors.New("startup action forbidden")
	ErrMemberNotFound      = errors.New("startup member not found")
	ErrMentorNotFound      = errors.New("mentor not found")
	ErrMemberAlreadyActive = errors.New("startup member already active")
	ErrIdempotencyConflict = errors.New("startup idempotency conflict")
)

type Member struct {
	PublicID string `json:"public_id"`
	Name     string `json:"name"`
	Avatar   string `json:"avatar,omitempty"`
	Role     string `json:"role"`
	Title    string `json:"title,omitempty"`
	Status   string `json:"status"`
}

type Milestone struct {
	PublicID    string `json:"public_id"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	TargetDate  string `json:"target_date,omitempty"`
	CompletedAt string `json:"completed_at,omitempty"`
	Status      string `json:"status"`
}

type Startup struct {
	PublicID         string      `json:"public_id"`
	Slug             string      `json:"slug"`
	Name             string      `json:"name"`
	Tagline          string      `json:"tagline,omitempty"`
	Pitch            string      `json:"pitch,omitempty"`
	Sector           string      `json:"sector,omitempty"`
	Stage            string      `json:"stage"`
	Country          string      `json:"country,omitempty"`
	Website          string      `json:"website,omitempty"`
	Logo             string      `json:"logo,omitempty"`
	Cover            string      `json:"cover,omitempty"`
	Status           string      `json:"status"`
	Role             string      `json:"role"`
	MembershipStatus string      `json:"membership_status"`
	CanManageMembers bool        `json:"can_manage_members"`
	CanManageContent bool        `json:"can_manage_content"`
	PublicURL        string      `json:"public_url"`
	Members          []Member    `json:"members"`
	Milestones       []Milestone `json:"milestones"`
	ProjectsCount    int         `json:"projects_count"`
	OpenJobsCount    int         `json:"open_jobs_count"`
	CreatedAt        string      `json:"created_at"`
	UpdatedAt        string      `json:"updated_at"`
}

type Workspace struct {
	Startups           []Startup           `json:"startups"`
	Invitations        []Startup           `json:"invitations"`
	Programs           []IncubationProgram `json:"programs"`
	MentorshipSessions []MentorshipSession `json:"mentorship_sessions"`
	CanCreatePrograms  bool                `json:"can_create_programs"`
}

type IncubationApplication struct {
	PublicID    string `json:"public_id"`
	StartupID   string `json:"startup_id"`
	StartupName string `json:"startup_name"`
	Motivation  string `json:"motivation,omitempty"`
	Status      string `json:"status"`
}

type IncubationProgram struct {
	PublicID            string                  `json:"public_id"`
	Slug                string                  `json:"slug"`
	Title               string                  `json:"title"`
	Description         string                  `json:"description,omitempty"`
	OrganizationID      string                  `json:"organization_id"`
	OrganizationName    string                  `json:"organization_name"`
	ApplicationsOpenAt  string                  `json:"applications_open_at,omitempty"`
	ApplicationsCloseAt string                  `json:"applications_close_at,omitempty"`
	StartsAt            string                  `json:"starts_at,omitempty"`
	EndsAt              string                  `json:"ends_at,omitempty"`
	Capacity            int                     `json:"capacity,omitempty"`
	Status              string                  `json:"status"`
	ApplicationsCount   int                     `json:"applications_count"`
	MyApplications      []IncubationApplication `json:"my_applications"`
	Applications        []IncubationApplication `json:"applications"`
	CanManage           bool                    `json:"can_manage"`
}

type MentorshipSession struct {
	PublicID        string `json:"public_id"`
	ProgramID       string `json:"program_id,omitempty"`
	ProgramTitle    string `json:"program_title,omitempty"`
	StartupID       string `json:"startup_id"`
	StartupName     string `json:"startup_name"`
	MentorID        string `json:"mentor_id"`
	MentorName      string `json:"mentor_name"`
	CreatedByID     string `json:"created_by_id"`
	CreatedByName   string `json:"created_by_name"`
	ScheduledAt     string `json:"scheduled_at"`
	DurationMinutes int    `json:"duration_minutes"`
	MeetingLink     string `json:"meeting_link,omitempty"`
	Agenda          string `json:"agenda,omitempty"`
	Notes           string `json:"notes,omitempty"`
	Status          string `json:"status"`
	CanManage       bool   `json:"can_manage"`
}

type CreateCommand struct {
	ActorID, IdempotencyKey, Name, Tagline, Pitch, Sector, Stage, Country, Website, Logo, Cover string
}

type InviteCommand struct {
	ActorID, IdempotencyKey, StartupID, Email, Role, Title string
}

type InvitationResponseCommand struct {
	ActorID, IdempotencyKey, StartupID, Action string
}

type MilestoneCommand struct {
	ActorID, IdempotencyKey, StartupID, Title, Description, TargetDate, Status string
}

type ProgramCreateCommand struct {
	ActorID, IdempotencyKey, Title, Description, ApplicationsOpenAt, ApplicationsCloseAt, StartsAt, EndsAt string
	Capacity                                                                                               int
}

type ProgramApplyCommand struct {
	ActorID, IdempotencyKey, ProgramID, StartupID, Motivation string
}

type ProgramDecisionCommand struct {
	ActorID, IdempotencyKey, ProgramID, ApplicationID, Status string
}

type MentorshipCreateCommand struct {
	ActorID, IdempotencyKey, StartupID, ProgramID, MentorEmail, ScheduledAt, MeetingLink, Agenda string
	DurationMinutes                                                                              int
}

type MentorshipStatusCommand struct {
	ActorID, IdempotencyKey, SessionID, Status, Notes string
}

type MutationResult struct {
	Kind     string `json:"kind"`
	PublicID string `json:"public_id"`
	Status   string `json:"status"`
	Reused   bool   `json:"reused"`
}

type Repository interface {
	Load(context.Context, string) (Workspace, error)
	Create(context.Context, CreateCommand) (MutationResult, error)
	Invite(context.Context, InviteCommand) (MutationResult, error)
	Respond(context.Context, InvitationResponseCommand) (MutationResult, error)
	CreateMilestone(context.Context, MilestoneCommand) (MutationResult, error)
	CreateProgram(context.Context, ProgramCreateCommand) (MutationResult, error)
	ApplyToProgram(context.Context, ProgramApplyCommand) (MutationResult, error)
	ReviewApplication(context.Context, ProgramDecisionCommand) (MutationResult, error)
	CreateMentorship(context.Context, MentorshipCreateCommand) (MutationResult, error)
	UpdateMentorshipStatus(context.Context, MentorshipStatusCommand) (MutationResult, error)
}
