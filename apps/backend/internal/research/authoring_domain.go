package research

import (
	"errors"
	"time"
)

var (
	ErrManagedNotFound    = errors.New("managed research record not found")
	ErrManagedLocked      = errors.New("managed research record is locked")
	ErrManagedIncomplete  = errors.New("managed research record is incomplete")
	ErrManagedSubject     = errors.New("managed research subject not found")
	ErrManagedIdentifier  = errors.New("managed research identifier already exists")
	ErrManagedIdempotency = errors.New("managed research idempotency conflict")
	ErrManagedFileLimit   = errors.New("managed research file limit reached")
	ErrManagedFileExists  = errors.New("managed research file already exists")
	ErrModerationState    = errors.New("research moderation state conflict")
)

type AuthoringLicense struct {
	Code  string `json:"code"`
	Label string `json:"label"`
	URL   string `json:"url,omitempty"`
}

type AuthoringOptions struct {
	Subjects          []Subject          `json:"subjects"`
	Types             []string           `json:"types"`
	Languages         []string           `json:"languages"`
	AccessLevels      []string           `json:"access_levels"`
	PublicationClaims []string           `json:"publication_claims"`
	ContributorRoles  []string           `json:"contributor_roles"`
	IdentifierSchemes []string           `json:"identifier_schemes"`
	Licenses          []AuthoringLicense `json:"licenses"`
}

type ManagedRecord struct {
	Record
	RightsConfirmed bool       `json:"rights_confirmed"`
	Edition         string     `json:"edition,omitempty"`
	EmbargoUntil    *time.Time `json:"embargo_until,omitempty"`
	ReviewerMessage string     `json:"reviewer_message,omitempty"`
	CanEdit         bool       `json:"can_edit"`
	CanSubmit       bool       `json:"can_submit"`
	EditorPath      string     `json:"editor_path"`
	PublicPath      string     `json:"public_path"`
	SubmittedAt     *time.Time `json:"submitted_at,omitempty"`
	ReviewedAt      *time.Time `json:"reviewed_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

type ManagedAffiliationInput struct {
	Name       string `json:"name"`
	Department string `json:"department"`
	Country    string `json:"country"`
	RORID      string `json:"ror_id"`
}

type ManagedContributorInput struct {
	DisplayName     string                    `json:"display_name"`
	GivenName       string                    `json:"given_name"`
	FamilyName      string                    `json:"family_name"`
	Role            string                    `json:"role"`
	ORCID           string                    `json:"orcid"`
	IsCorresponding bool                      `json:"is_corresponding"`
	Affiliations    []ManagedAffiliationInput `json:"affiliations"`
}

type ManagedIdentifierInput struct {
	Scheme string `json:"scheme"`
	Value  string `json:"value"`
}

type ManagedRecordInput struct {
	Type             string                    `json:"type"`
	Language         string                    `json:"language"`
	Locale           string                    `json:"locale"`
	Title            string                    `json:"title"`
	Abstract         string                    `json:"abstract"`
	Description      string                    `json:"description"`
	Methodology      string                    `json:"methodology"`
	Results          string                    `json:"results"`
	Limitations      string                    `json:"limitations"`
	Context          string                    `json:"context"`
	PublicationClaim string                    `json:"publication_claim"`
	AccessLevel      string                    `json:"access_level"`
	RightsConfirmed  bool                      `json:"rights_confirmed"`
	LicenseCode      string                    `json:"license_code"`
	LicenseURL       string                    `json:"license_url"`
	PublicationDate  string                    `json:"publication_date"`
	EmbargoUntil     *time.Time                `json:"embargo_until"`
	JournalTitle     string                    `json:"journal_title"`
	Volume           string                    `json:"volume"`
	Issue            string                    `json:"issue"`
	PageRange        string                    `json:"page_range"`
	Publisher        string                    `json:"publisher"`
	Edition          string                    `json:"edition"`
	Institution      string                    `json:"institution"`
	Degree           string                    `json:"degree"`
	ConferenceName   string                    `json:"conference_name"`
	Country          string                    `json:"country"`
	ExternalURL      string                    `json:"external_url"`
	SubjectIDs       []string                  `json:"subject_ids"`
	Keywords         []string                  `json:"keywords"`
	Contributors     []ManagedContributorInput `json:"contributors"`
	Identifiers      []ManagedIdentifierInput  `json:"identifiers"`
}

type ManagedCommand struct {
	ActorID        string
	Identifier     string
	IdempotencyKey string
	Locale         string
	CanManageAll   bool
	Input          ManagedRecordInput
}

type ManagedMutation struct {
	Record ManagedRecord `json:"record"`
	Reused bool          `json:"reused"`
}

type ManagedQuery struct {
	ActorID string
	Status  string
	Search  string
	Locale  string
	Page    int
	PerPage int
}

type ManagedPage struct {
	Items []ManagedRecord `json:"items"`
	Page  PageMeta        `json:"pagination"`
}

type ModerationQuery struct {
	Status  string
	Search  string
	Locale  string
	Page    int
	PerPage int
}

type ModerationPage = ManagedPage

type ModerationCommand struct {
	ActorID        string
	Identifier     string
	Decision       string
	Reason         string
	IdempotencyKey string
	Locale         string
}
