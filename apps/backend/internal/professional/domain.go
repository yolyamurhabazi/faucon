package professional

import "context"

const (
	defaultPageSize = 12
	maximumPageSize = 48
)

type DirectoryQuery struct {
	Search          string
	Skill           string
	Availability    string
	Location        string
	WorkArrangement string
	Sort            string
	Locale          string
	FreelancersOnly bool
	Page            int
	PerPage         int
}

type PageMeta struct {
	CurrentPage int `json:"current_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
	LastPage    int `json:"last_page"`
}

type Skill struct {
	PublicID      string `json:"public_id"`
	Slug          string `json:"slug"`
	Title         string `json:"title"`
	Category      string `json:"category,omitempty"`
	Level         int    `json:"level"`
	Progress      int    `json:"progress"`
	Status        string `json:"status"`
	EvidenceCount int    `json:"evidence_count"`
	Verified      bool   `json:"verified"`
}

type ProfileMetrics struct {
	VisibleSkills    int `json:"visible_skills"`
	VerifiedEvidence int `json:"verified_evidence"`
	Certificates     int `json:"certificates"`
	Publications     int `json:"publications"`
}

type Profile struct {
	PublicID             string         `json:"public_id"`
	AccountPublicID      string         `json:"account_public_id"`
	Slug                 string         `json:"slug"`
	URL                  string         `json:"url"`
	DisplayName          string         `json:"display_name"`
	Avatar               string         `json:"avatar,omitempty"`
	ProfessionalTitle    string         `json:"professional_title,omitempty"`
	Summary              string         `json:"summary,omitempty"`
	Availability         string         `json:"availability"`
	Location             string         `json:"location,omitempty"`
	PreferredArrangement string         `json:"preferred_work_arrangement,omitempty"`
	PreferredCurrency    string         `json:"preferred_currency,omitempty"`
	ContactVerified      bool           `json:"contact_verified"`
	Skills               []Skill        `json:"skills"`
	Metrics              ProfileMetrics `json:"metrics"`
	accountID            string
}

type DirectoryPage struct {
	Items []Profile
	Page  PageMeta
}

type Repository interface {
	List(context.Context, DirectoryQuery) (DirectoryPage, error)
	FindPublic(context.Context, string, string) (Profile, error)
}

type CredentialIssuer struct {
	Name      string `json:"name"`
	Portfolio string `json:"portfolio,omitempty"`
}

type CredentialIntegrity struct {
	Algorithm string `json:"algorithm"`
	Digest    string `json:"digest"`
}

// Credential is a public, selectively disclosed proof. It deliberately omits
// contact details, evidence metadata and internal identifiers.
type Credential struct {
	ID              string              `json:"id"`
	Holder          string              `json:"holder"`
	Skill           string              `json:"skill"`
	Type            string              `json:"type"`
	Level           int                 `json:"level"`
	Score           *int                `json:"score"`
	VerifiedAt      string              `json:"verified_at"`
	SkillTitle      string              `json:"skill_title"`
	HolderName      string              `json:"holder_name"`
	HolderPortfolio string              `json:"holder_portfolio"`
	Issuer          *CredentialIssuer   `json:"issuer"`
	IssuedAt        string              `json:"issued_at"`
	Verified        bool                `json:"verified"`
	Integrity       CredentialIntegrity `json:"integrity"`
	VerificationURL string              `json:"verification_url"`
}

type CredentialRepository interface {
	FindCredential(context.Context, string, string) (Credential, error)
}
