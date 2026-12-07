package ecosystem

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

type Skill struct {
	PublicID    string `json:"public_id"`
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Importance  string `json:"importance"`
	TargetLevel int    `json:"target_level"`
	Weight      int    `json:"weight"`
}

type ProjectMedia struct {
	PublicID string `json:"public_id"`
	Type     string `json:"type"`
	URL      string `json:"url"`
	Title    string `json:"title,omitempty"`
	Order    int    `json:"order"`
}

type Member struct {
	Person Person `json:"person"`
	Role   string `json:"role"`
	Title  string `json:"title,omitempty"`
}

type StartupReference struct {
	PublicID string `json:"public_id"`
	Slug     string `json:"slug"`
	Name     string `json:"name"`
}

type ProjectMetrics struct {
	Reactions int `json:"reactions"`
	Comments  int `json:"comments"`
	Members   int `json:"members"`
}

type Project struct {
	PublicID                string            `json:"public_id"`
	Slug                    string            `json:"slug"`
	URL                     string            `json:"url"`
	Title                   string            `json:"title"`
	Summary                 string            `json:"summary,omitempty"`
	Description             string            `json:"description,omitempty"`
	Cover                   string            `json:"cover,omitempty"`
	DemoURL                 string            `json:"demo_url,omitempty"`
	RepositoryURL           string            `json:"repository_url,omitempty"`
	Origin                  string            `json:"origin"`
	Visibility              string            `json:"visibility"`
	LookingForCollaborators bool              `json:"looking_for_collaborators"`
	Owner                   Person            `json:"owner"`
	Startup                 *StartupReference `json:"startup,omitempty"`
	Skills                  []Skill           `json:"skills"`
	Media                   []ProjectMedia    `json:"media"`
	Members                 []Member          `json:"members"`
	Metrics                 ProjectMetrics    `json:"metrics"`
	CreatedAt               string            `json:"created_at"`
	UpdatedAt               string            `json:"updated_at"`
	internalID              string
}

type ProjectQuery struct {
	Search        string
	Skill         string
	Origin        string
	Collaborators bool
	Sort          string
	Locale        string
	Page          int
	PerPage       int
}

type ProjectPage struct {
	Items []Project
	Page  PageMeta
}

type StartupMilestone struct {
	PublicID    string `json:"public_id"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	TargetDate  string `json:"target_date,omitempty"`
	CompletedAt string `json:"completed_at,omitempty"`
	Status      string `json:"status"`
}

type StartupProject struct {
	PublicID string `json:"public_id"`
	Slug     string `json:"slug"`
	Title    string `json:"title"`
	Summary  string `json:"summary,omitempty"`
	Cover    string `json:"cover,omitempty"`
}

type StartupJob struct {
	PublicID        string `json:"public_id"`
	Slug            string `json:"slug"`
	Title           string `json:"title"`
	Summary         string `json:"summary,omitempty"`
	WorkArrangement string `json:"work_arrangement"`
}

type StartupMetrics struct {
	Members       int `json:"members"`
	Projects      int `json:"projects"`
	OpenJobs      int `json:"open_jobs"`
	OpenMissions  int `json:"open_missions"`
	Opportunities int `json:"opportunities"`
}

type Startup struct {
	PublicID        string             `json:"public_id"`
	Slug            string             `json:"slug"`
	URL             string             `json:"url"`
	Name            string             `json:"name"`
	Tagline         string             `json:"tagline,omitempty"`
	Pitch           string             `json:"pitch,omitempty"`
	Sector          string             `json:"sector,omitempty"`
	Stage           string             `json:"stage"`
	Country         string             `json:"country,omitempty"`
	Website         string             `json:"website,omitempty"`
	Logo            string             `json:"logo,omitempty"`
	Cover           string             `json:"cover,omitempty"`
	PitchDeck       string             `json:"pitch_deck,omitempty"`
	PitchVisibility string             `json:"pitch_visibility"`
	Traction        map[string]any     `json:"traction"`
	Owner           Person             `json:"owner"`
	Members         []Member           `json:"members"`
	Milestones      []StartupMilestone `json:"milestones"`
	Projects        []StartupProject   `json:"projects"`
	Jobs            []StartupJob       `json:"jobs"`
	Metrics         StartupMetrics     `json:"metrics"`
	CreatedAt       string             `json:"created_at"`
	UpdatedAt       string             `json:"updated_at"`
	internalID      string
}

type StartupQuery struct {
	Search  string
	Sector  string
	Stage   string
	Country string
	Sort    string
	Locale  string
	Page    int
	PerPage int
}

type StartupPage struct {
	Items []Startup
	Page  PageMeta
}

type Repository interface {
	ListProjects(context.Context, ProjectQuery) (ProjectPage, error)
	FindProject(context.Context, string, string) (Project, error)
	ListStartups(context.Context, StartupQuery) (StartupPage, error)
	FindStartup(context.Context, string, string) (Startup, error)
}
