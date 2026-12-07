package career

import (
	"context"
	"errors"
	"time"
)

var (
	ErrApplicationNotFound = errors.New("job application not found")
	ErrJobClosed           = errors.New("job applications are closed")
	ErrOwnJob              = errors.New("job creator cannot apply")
	ErrAlreadyApplied      = errors.New("active job application already exists")
	ErrApplicationDenied   = errors.New("job application access denied")
	ErrVersionConflict     = errors.New("job application version conflict")
	ErrInvalidTransition   = errors.New("job application transition is invalid")
)

type ApplicationJob struct {
	PublicID string `json:"public_id"`
	Slug     string `json:"slug"`
	Title    string `json:"title"`
	Expired  bool   `json:"expired"`
}

type Interview struct {
	PublicID      string `json:"public_id"`
	ScheduledAt   string `json:"scheduled_at"`
	Duration      int    `json:"duration_minutes"`
	Mode          string `json:"mode"`
	Location      string `json:"location,omitempty"`
	MeetingURL    string `json:"meeting_url,omitempty"`
	CandidateNote string `json:"candidate_note,omitempty"`
	Status        string `json:"status"`
	CreatedAt     string `json:"created_at"`
	PrivateNote   string `json:"private_note,omitempty"`
}

type Application struct {
	PublicID     string         `json:"public_id"`
	Job          ApplicationJob `json:"job"`
	Applicant    *Person        `json:"applicant,omitempty"`
	CoverLetter  string         `json:"cover_letter,omitempty"`
	ResumeLegacy *int64         `json:"resume_legacy_id,omitempty"`
	Status       string         `json:"status"`
	PrivateNotes string         `json:"private_notes,omitempty"`
	Version      int            `json:"version"`
	SubmittedAt  string         `json:"submitted_at"`
	UpdatedAt    string         `json:"updated_at"`
	Interviews   []Interview    `json:"interviews"`
	internalID   string
}

type ApplicationContext struct {
	Job         ApplicationJob `json:"job"`
	Application *Application   `json:"application,omitempty"`
	CanApply    bool           `json:"can_apply"`
	Reason      string         `json:"reason,omitempty"`
}

type ApplicationPage struct {
	Items []Application
	Page  PageMeta
}

type ApplicationQuery struct {
	Status  string
	Search  string
	Locale  string
	Page    int
	PerPage int
}

type SubmitApplicationCommand struct {
	JobIdentifier  string
	ApplicantID    string
	SubmissionKey  string
	CoverLetter    string
	ResumeLegacyID *int64
}

type ApplicationMutationResult struct {
	Application Application `json:"application"`
	Reused      bool        `json:"reused"`
}

type PipelineCommand struct {
	JobIdentifier string
	ApplicationID string
	ActorID       string
	Status        string
	PrivateNotes  *string
	Note          string
	Version       int
}

type InterviewCommand struct {
	JobIdentifier string
	ApplicationID string
	ActorID       string
	ScheduledAt   time.Time
	Duration      int
	Mode          string
	Location      string
	MeetingURL    string
	CandidateNote string
	PrivateNote   string
	Version       int
}

type ApplicationRepository interface {
	GetApplicationContext(context.Context, string, string, string) (ApplicationContext, error)
	SubmitApplication(context.Context, SubmitApplicationCommand, string) (ApplicationMutationResult, error)
	ListApplicantApplications(context.Context, string, ApplicationQuery) (ApplicationPage, error)
	WithdrawApplication(context.Context, string, string, int, string) (Application, error)
	ListRecruiterApplications(context.Context, string, string, ApplicationQuery) (ApplicationPage, error)
	UpdatePipeline(context.Context, PipelineCommand, string) (Application, error)
	ScheduleInterview(context.Context, InterviewCommand, string) (Application, error)
}
