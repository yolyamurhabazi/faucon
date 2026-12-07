package career

import "context"

const (
	defaultPageSize = 12
	maximumPageSize = 48
)

type PageMeta struct {
	CurrentPage int `json:"current_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
	LastPage    int `json:"last_page"`
}

type Person struct {
	PublicID          string `json:"public_id"`
	DisplayName       string `json:"display_name"`
	Avatar            string `json:"avatar,omitempty"`
	PortfolioSlug     string `json:"portfolio_slug,omitempty"`
	ProfessionalTitle string `json:"professional_title,omitempty"`
}

type NamedResource struct {
	PublicID string `json:"public_id"`
	Title    string `json:"title"`
}

type StartupReference struct {
	PublicID string `json:"public_id"`
	Slug     string `json:"slug"`
	Name     string `json:"name"`
}

type Skill struct {
	PublicID    string `json:"public_id"`
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Importance  string `json:"importance"`
	TargetLevel int    `json:"target_level"`
	Weight      int    `json:"weight"`
}

type Salary struct {
	Type       string `json:"type"`
	FixedMinor *int64 `json:"fixed_minor,omitempty"`
	MinMinor   *int64 `json:"min_minor,omitempty"`
	MaxMinor   *int64 `json:"max_minor,omitempty"`
	Currency   string `json:"currency,omitempty"`
	Period     string `json:"period"`
}

type Job struct {
	PublicID        string            `json:"public_id"`
	Slug            string            `json:"slug"`
	URL             string            `json:"url"`
	Title           string            `json:"title"`
	Summary         string            `json:"summary,omitempty"`
	Description     string            `json:"description,omitempty"`
	ImportantNotes  string            `json:"important_notes,omitempty"`
	SEODescription  string            `json:"seo_description,omitempty"`
	Thumbnail       string            `json:"thumbnail,omitempty"`
	Cover           string            `json:"cover,omitempty"`
	Icon            string            `json:"icon,omitempty"`
	Video           string            `json:"video,omitempty"`
	Creator         Person            `json:"creator"`
	Startup         *StartupReference `json:"startup,omitempty"`
	Category        *NamedResource    `json:"category,omitempty"`
	EmploymentType  *NamedResource    `json:"employment_type,omitempty"`
	Experience      *NamedResource    `json:"experience_level,omitempty"`
	Skills          []Skill           `json:"skills"`
	WorkArrangement string            `json:"work_arrangement"`
	Salary          Salary            `json:"salary"`
	CompanySize     *int              `json:"company_size,omitempty"`
	HiringCount     *int              `json:"hiring_count,omitempty"`
	HiringEndAt     string            `json:"hiring_end_at,omitempty"`
	Expired         bool              `json:"expired"`
	Country         string            `json:"country,omitempty"`
	Location        string            `json:"location,omitempty"`
	Applications    int               `json:"applications"`
	CreatedAt       string            `json:"created_at"`
	UpdatedAt       string            `json:"updated_at"`
	internalID      string
}

type Query struct {
	Search          string
	Skill           string
	Category        string
	WorkArrangement string
	PaymentType     string
	Country         string
	Sort            string
	Locale          string
	Page            int
	PerPage         int
}

type Page struct {
	Items []Job
	Page  PageMeta
}

type Repository interface {
	ListJobs(context.Context, Query) (Page, error)
	FindJob(context.Context, string, string) (Job, error)
}
