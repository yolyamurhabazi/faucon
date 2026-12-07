package instructorapplications

import (
	"context"
	"errors"
	"io"
	"time"
)

var (
	ErrNotFound            = errors.New("instructor application not found")
	ErrStateConflict       = errors.New("instructor application state conflict")
	ErrIdempotencyConflict = errors.New("instructor application idempotency conflict")
	ErrIdempotencyBusy     = errors.New("instructor application mutation in progress")
	ErrInvalidCategories   = errors.New("instructor application categories invalid")
	ErrRequirements        = errors.New("instructor application requirements incomplete")
	ErrFileNotFound        = errors.New("instructor application file not found")
	ErrUnsafeFile          = errors.New("unsafe instructor application file")
	ErrStoragePath         = errors.New("invalid instructor application storage path")
	ErrVersionConflict     = errors.New("instructor application version conflict")
	ErrRoleUnavailable     = errors.New("requested instructor role unavailable")
	ErrSelfReview          = errors.New("reviewer cannot decide own instructor application")
)

type Category struct {
	PublicID string `json:"public_id"`
	ParentID string `json:"parent_id,omitempty"`
	Slug     string `json:"slug"`
	Title    string `json:"title"`
}

type RegistrationPackage struct {
	PublicID    string         `json:"public_id"`
	Audience    string         `json:"audience"`
	Title       string         `json:"title"`
	Description string         `json:"description,omitempty"`
	Duration    int            `json:"duration_days"`
	PriceMinor  int64          `json:"price_minor"`
	Currency    string         `json:"currency"`
	Icon        string         `json:"icon,omitempty"`
	Limits      map[string]any `json:"limits"`
}

type File struct {
	PublicID     string    `json:"public_id"`
	Purpose      string    `json:"purpose"`
	OriginalName string    `json:"original_name"`
	MIMEType     string    `json:"mime_type"`
	Extension    string    `json:"extension"`
	SizeBytes    int64     `json:"size_bytes"`
	ScanStatus   string    `json:"scan_status"`
	CreatedAt    time.Time `json:"created_at"`
}

type Application struct {
	PublicID      string     `json:"public_id"`
	RequestedRole string     `json:"requested_role"`
	Description   string     `json:"description,omitempty"`
	Status        string     `json:"status"`
	CategoryIDs   []string   `json:"category_ids"`
	Files         []File     `json:"files"`
	SubmittedAt   *time.Time `json:"submitted_at,omitempty"`
	ReviewNote    string     `json:"review_note,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

type ReviewApplication struct {
	Application
	AccountID      string     `json:"account_id"`
	LegacyID       *int64     `json:"legacy_id,omitempty"`
	DisplayName    string     `json:"display_name"`
	Email          string     `json:"email,omitempty"`
	AvatarURL      string     `json:"avatar_url,omitempty"`
	CategoryTitles []string   `json:"category_titles"`
	Version        int64      `json:"version"`
	ReviewerName   string     `json:"reviewer_name,omitempty"`
	ReviewedAt     *time.Time `json:"reviewed_at,omitempty"`
}

type ReviewQuery struct {
	Search        string
	Status        string
	RequestedRole string
	Page          int
	PerPage       int
}

type ReviewPageMetadata struct {
	CurrentPage int `json:"current_page"`
	LastPage    int `json:"last_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
}

type ReviewPage struct {
	Items []ReviewApplication
	Page  ReviewPageMetadata
}

type ReviewCommand struct {
	ActorID         string
	ApplicationID   string
	IdempotencyKey  string
	Decision        string
	Note            string
	ExpectedVersion int64
}

type ReviewReceipt struct {
	Application     ReviewApplication `json:"application"`
	Reused          bool              `json:"reused,omitempty"`
	RevokedSessions int64             `json:"revoked_sessions,omitempty"`
}

type PrivateFile struct {
	StoragePath  string
	OriginalName string
	MIMEType     string
	SizeBytes    int64
}

type Workspace struct {
	Application     *Application          `json:"application"`
	Categories      []Category            `json:"categories"`
	Packages        []RegistrationPackage `json:"packages"`
	PackagesEnabled bool                  `json:"packages_enabled"`
	FilePolicy      FilePolicy            `json:"file_policy"`
}

type FilePolicy struct {
	MaximumBytes        int64    `json:"maximum_bytes"`
	Extensions          []string `json:"extensions"`
	IdentityRequired    bool     `json:"identity_required"`
	CertificateRequired bool     `json:"certificate_required"`
}

type DraftInput struct {
	RequestedRole string   `json:"requested_role"`
	Description   string   `json:"description"`
	CategoryIDs   []string `json:"category_ids"`
}

type DraftCommand struct {
	ActorID        string
	IdempotencyKey string
	Input          DraftInput
}

type StoredFileInput struct {
	PublicID     string
	Purpose      string
	StorageDisk  string
	StoragePath  string
	OriginalName string
	MIMEType     string
	Extension    string
	SizeBytes    int64
	Checksum     string
	ScanStatus   string
}

type FileCommand struct {
	ActorID        string
	IdempotencyKey string
	Input          StoredFileInput
}

type DeleteFileCommand struct {
	ActorID        string
	FileID         string
	IdempotencyKey string
}

type SubmitCommand struct {
	ActorID        string
	IdempotencyKey string
}

type Mutation struct {
	Application Application `json:"application"`
	Reused      bool        `json:"reused"`
	RemovedPath string      `json:"-"`
}

type Repository interface {
	Workspace(context.Context, string, string, FilePolicy) (Workspace, error)
	SaveDraft(context.Context, DraftCommand) (Mutation, error)
	AddFile(context.Context, FileCommand) (Mutation, error)
	DeleteFile(context.Context, DeleteFileCommand) (Mutation, error)
	Submit(context.Context, SubmitCommand) (Mutation, error)
}

type AdministrationRepository interface {
	ListForReview(context.Context, ReviewQuery, string) (ReviewPage, error)
	ReviewApplication(context.Context, string, string) (ReviewApplication, error)
	Decide(context.Context, ReviewCommand, string) (ReviewReceipt, error)
	ResolvePrivateFile(context.Context, string, string) (PrivateFile, error)
}

type StoredFile struct {
	StoragePath string
	SizeBytes   int64
	Checksum    string
}

type FileStore interface {
	Save(context.Context, string, string, string, io.Reader) (StoredFile, error)
	Remove(context.Context, string) error
}

type PrivateFileStore interface {
	Open(context.Context, string) (io.ReadCloser, error)
}
