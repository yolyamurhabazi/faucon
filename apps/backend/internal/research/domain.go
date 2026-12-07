package research

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

const (
	defaultPageSize = 20
	maximumPageSize = 100
)

var (
	ErrInteractionNotFound    = errors.New("research interaction target not found")
	ErrInteractionBlocked     = errors.New("research interaction blocked")
	ErrInteractionParent      = errors.New("invalid research comment parent")
	ErrInteractionIdempotency = errors.New("research interaction idempotency conflict")
	ErrReportExists           = errors.New("an open research report already exists")
	ErrReportOwnContent       = errors.New("own research content cannot be reported")
	ErrReportState            = errors.New("research report state does not allow this decision")
)

type CatalogQuery struct {
	Search           string
	Type             string
	Subject          string
	Author           string
	Institution      string
	Language         string
	Country          string
	LicenseCode      string
	PublicationClaim string
	Availability     string
	Sort             string
	Locale           string
	YearFrom         int
	YearTo           int
	Page             int
	PerPage          int
}

type PageMeta struct {
	CurrentPage int `json:"current_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
	LastPage    int `json:"last_page"`
}

type Subject struct {
	PublicID    string `json:"public_id"`
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Records     int    `json:"records_count"`
	IsPrimary   bool   `json:"is_primary,omitempty"`
}

type Affiliation struct {
	Name       string `json:"name"`
	Department string `json:"department,omitempty"`
	Country    string `json:"country,omitempty"`
	RORID      string `json:"ror_id,omitempty"`
}

type Contributor struct {
	PublicID        string        `json:"public_id"`
	DisplayName     string        `json:"display_name"`
	GivenName       string        `json:"given_name,omitempty"`
	FamilyName      string        `json:"family_name,omitempty"`
	Role            string        `json:"role"`
	ORCID           string        `json:"orcid,omitempty"`
	ORCIDVerified   bool          `json:"orcid_verified"`
	IsCorresponding bool          `json:"is_corresponding"`
	Affiliations    []Affiliation `json:"affiliations"`
}

type Identifier struct {
	Scheme      string `json:"scheme"`
	Value       string `json:"value"`
	Verified    bool   `json:"verified"`
	ResolverURL string `json:"resolver_url,omitempty"`
}

type License struct {
	Code string `json:"code,omitempty"`
	URL  string `json:"url,omitempty"`
}

type Metrics struct {
	Views      int64 `json:"views"`
	Downloads  int64 `json:"downloads"`
	Comments   int64 `json:"comments"`
	Reactions  int64 `json:"reactions"`
	Bookmarks  int64 `json:"bookmarks"`
	References int64 `json:"references"`
}

type CommentAuthor struct {
	PublicID    string `json:"public_id"`
	DisplayName string `json:"display_name"`
}

type Comment struct {
	PublicID       string        `json:"public_id"`
	Body           string        `json:"body"`
	GIFURL         string        `json:"gif_url,omitempty"`
	CreatedAt      time.Time     `json:"created_at"`
	Author         CommentAuthor `json:"author"`
	Reactions      int64         `json:"reactions"`
	ViewerReaction string        `json:"viewer_reaction,omitempty"`
	Owner          bool          `json:"owner"`
	Replies        []Comment     `json:"replies"`
}

type ViewerState struct {
	Authenticated bool   `json:"authenticated"`
	Reaction      string `json:"reaction,omitempty"`
	Bookmarked    bool   `json:"bookmarked"`
	Owner         bool   `json:"owner"`
}

type File struct {
	PublicID     string     `json:"public_id"`
	Role         string     `json:"role"`
	Name         string     `json:"name"`
	MIMEType     string     `json:"mime_type"`
	SizeBytes    int64      `json:"size_bytes"`
	AccessLevel  string     `json:"access_level"`
	EmbargoUntil *time.Time `json:"embargo_until,omitempty"`
	ScanStatus   string     `json:"scan_status,omitempty"`
	Downloads    int64      `json:"download_count,omitempty"`
}

type FileDelivery struct {
	File
	StorageDisk        string
	StoragePath        string
	Checksum           string
	ScanStatus         string
	RecordID           string
	RecordOwnerID      string
	RecordStatus       string
	RecordAccessLevel  string
	RecordEmbargoUntil *time.Time
	Blocked            bool
}

type FileMetric struct {
	RecordID    string
	FileID      string
	AccountID   string
	EventType   string
	VisitorHash string
	Metadata    json.RawMessage
	OccurredAt  time.Time
}

type Reference struct {
	Position        int             `json:"position"`
	DOI             string          `json:"doi,omitempty"`
	Title           string          `json:"title,omitempty"`
	RawCitation     string          `json:"raw_citation"`
	Authors         json.RawMessage `json:"authors,omitempty"`
	PublicationYear int             `json:"publication_year,omitempty"`
	URL             string          `json:"url,omitempty"`
}

type Journal struct {
	Title  string `json:"title,omitempty"`
	Volume string `json:"volume,omitempty"`
	Issue  string `json:"issue,omitempty"`
	Pages  string `json:"pages,omitempty"`
}

type Record struct {
	PublicID         string        `json:"public_id"`
	Slug             string        `json:"slug"`
	URL              string        `json:"url"`
	Type             string        `json:"type"`
	Title            string        `json:"title"`
	Abstract         string        `json:"abstract,omitempty"`
	Description      string        `json:"description,omitempty"`
	Methodology      string        `json:"methodology,omitempty"`
	Results          string        `json:"results,omitempty"`
	Limitations      string        `json:"limitations,omitempty"`
	Context          string        `json:"context,omitempty"`
	Language         string        `json:"language"`
	Status           string        `json:"status"`
	PublicationClaim string        `json:"publication_claim"`
	AccessLevel      string        `json:"access_level"`
	License          License       `json:"license"`
	PublicationDate  string        `json:"publication_date,omitempty"`
	PublishedAt      *time.Time    `json:"published_at,omitempty"`
	Subjects         []Subject     `json:"subjects"`
	Keywords         []string      `json:"keywords"`
	Contributors     []Contributor `json:"contributors"`
	Identifiers      []Identifier  `json:"identifiers"`
	Metrics          Metrics       `json:"metrics"`
	Journal          Journal       `json:"journal,omitempty"`
	Publisher        string        `json:"publisher,omitempty"`
	Institution      string        `json:"institution,omitempty"`
	Degree           string        `json:"degree,omitempty"`
	ConferenceName   string        `json:"conference_name,omitempty"`
	Country          string        `json:"country,omitempty"`
	ExternalURL      string        `json:"external_url,omitempty"`
	Files            []File        `json:"files,omitempty"`
	References       []Reference   `json:"references,omitempty"`
	Comments         []Comment     `json:"comments,omitempty"`
	Viewer           ViewerState   `json:"viewer"`
}

type CatalogPage struct {
	Items []Record `json:"items"`
	Page  PageMeta `json:"pagination"`
}

type AuthorCatalog struct {
	Contributor Contributor `json:"contributor"`
	Items       []Record    `json:"items"`
}

type OAIQuery struct {
	Identifier string
	Type       string
	Locale     string
	From       *time.Time
	Until      *time.Time
	Limit      int
}

type OAIRecord struct {
	Record    Record
	UpdatedAt time.Time
}

type Repository interface {
	List(context.Context, CatalogQuery) (CatalogPage, error)
	FindPublic(context.Context, string, string) (Record, error)
	FindAuthor(context.Context, string) (Contributor, error)
	Subjects(context.Context, string) ([]Subject, error)
}

type AuthoringRepository interface {
	AuthoringOptions(context.Context, string) (AuthoringOptions, error)
	ListManaged(context.Context, ManagedQuery) (ManagedPage, error)
	FindManaged(context.Context, string, string, string, bool) (ManagedRecord, error)
	CreateManaged(context.Context, ManagedCommand) (ManagedMutation, error)
	UpdateManaged(context.Context, ManagedCommand) (ManagedMutation, error)
	SubmitManaged(context.Context, ManagedCommand) (ManagedMutation, error)
	ListModeration(context.Context, ModerationQuery) (ModerationPage, error)
	Moderate(context.Context, ModerationCommand) (ManagedMutation, error)
}

type InteroperabilityRepository interface {
	ListOAI(context.Context, OAIQuery) ([]OAIRecord, error)
	EarliestOAIDatestamp(context.Context) (time.Time, error)
}

type FileDeliveryRepository interface {
	FindFileDelivery(context.Context, string, string, string) (FileDelivery, error)
	RecordFileMetric(context.Context, FileMetric) (bool, error)
}

type InteractionAction struct {
	Active bool   `json:"active"`
	Type   string `json:"type,omitempty"`
	Count  int64  `json:"count"`
	Reused bool   `json:"reused"`
}

type InteractionCommand struct {
	ActorID        string
	TargetID       string
	Type           string
	IdempotencyKey string
}

type CommentCommand struct {
	ActorID        string
	RecordID       string
	ParentID       string
	Body           string
	IdempotencyKey string
}

type CommentMutation struct {
	Comment Comment `json:"comment"`
	Count   int64   `json:"count"`
	Reused  bool    `json:"reused"`
}

type InteractionRepository interface {
	FindPublicForViewer(context.Context, string, string, string) (Record, error)
	ToggleRecordReaction(context.Context, InteractionCommand) (InteractionAction, error)
	ToggleCommentReaction(context.Context, InteractionCommand) (InteractionAction, error)
	ToggleBookmark(context.Context, InteractionCommand) (InteractionAction, error)
	CreateComment(context.Context, CommentCommand) (CommentMutation, error)
}

type ResearchGovernanceRepository interface {
	ReportResearch(context.Context, ReportCommand) (ReportMutation, error)
	ListReports(context.Context, ReportQuery) (ReportPage, error)
	DecideReport(context.Context, ReportDecisionCommand) (ReportDecisionMutation, error)
}

type ReportCommand struct {
	ActorID        string
	TargetID       string
	TargetType     string
	Reason         string
	Details        string
	IdempotencyKey string
}

type ReportMutation struct {
	PublicID string `json:"public_id"`
	Status   string `json:"status"`
	Reused   bool   `json:"reused"`
}

type ModerationReport struct {
	PublicID       string    `json:"public_id"`
	TargetType     string    `json:"target_type"`
	TargetPublicID string    `json:"target_public_id"`
	RecordPublicID string    `json:"record_public_id"`
	RecordSlug     string    `json:"record_slug"`
	RecordTitle    string    `json:"record_title"`
	TargetExcerpt  string    `json:"target_excerpt,omitempty"`
	ReporterName   string    `json:"reporter_name"`
	Reason         string    `json:"reason"`
	Details        string    `json:"details,omitempty"`
	RiskScore      int       `json:"risk_score"`
	Status         string    `json:"status"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type ReportQuery struct {
	Status  string
	Search  string
	Locale  string
	Page    int
	PerPage int
}

type ReportPage struct {
	Items []ModerationReport `json:"items"`
	Page  PageMeta           `json:"pagination"`
}

type ReportDecisionCommand struct {
	ModeratorID    string
	ReportID       string
	Action         string
	Note           string
	Locale         string
	IdempotencyKey string
}

type ReportDecisionMutation struct {
	Report ModerationReport `json:"report"`
	Action string           `json:"action"`
	Reused bool             `json:"reused"`
}

type ManagedFileInput struct {
	PublicID     string
	StorageDisk  string
	StoragePath  string
	OriginalName string
	MIMEType     string
	Extension    string
	SizeBytes    int64
	Checksum     string
	Role         string
	AccessLevel  string
	EmbargoUntil *time.Time
	ScanStatus   string
}

type ManagedFileCommand struct {
	ActorID        string
	Identifier     string
	IdempotencyKey string
	CanManageAll   bool
	MaximumFiles   int
	Input          ManagedFileInput
}

type ManagedFileMutation struct {
	File   File `json:"file"`
	Reused bool `json:"reused"`
}

type ManagedFileDeleteCommand struct {
	ActorID        string
	Identifier     string
	FileID         string
	IdempotencyKey string
	CanManageAll   bool
}

type ManagedFileRepository interface {
	CreateManagedFile(context.Context, ManagedFileCommand) (ManagedFileMutation, error)
	DeleteManagedFile(context.Context, ManagedFileDeleteCommand) (ManagedFileMutation, error)
}
