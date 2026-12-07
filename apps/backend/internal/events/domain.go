package events

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound            = errors.New("event not found")
	ErrBlocked             = errors.New("event interaction blocked")
	ErrIdempotencyConflict = errors.New("event idempotency conflict")
)

const (
	defaultPageSize = 9
	maximumPageSize = 48
)

type Query struct {
	Search   string
	Type     string
	Timing   string
	Category string
	Sort     string
	Locale   string
	ViewerID string
	Page     int
	PerPage  int
}

type PageMeta struct {
	CurrentPage int `json:"current_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
	LastPage    int `json:"last_page"`
}

type Creator struct {
	PublicID    string `json:"public_id"`
	Username    string `json:"username,omitempty"`
	DisplayName string `json:"display_name"`
	Avatar      string `json:"avatar,omitempty"`
	Headline    string `json:"headline,omitempty"`
	Verified    bool   `json:"verified"`
}

type Category struct {
	PublicID string `json:"public_id"`
	Slug     string `json:"slug"`
	Title    string `json:"title"`
	Events   int    `json:"events"`
}

type PriceRange struct {
	MinimumMinor *int64 `json:"minimum_minor"`
	MaximumMinor *int64 `json:"maximum_minor"`
	Currency     string `json:"currency"`
}

type Metrics struct {
	Sales    int64 `json:"sales"`
	Capacity *int  `json:"capacity"`
	Tickets  int   `json:"tickets"`
}

type Event struct {
	PublicID           string     `json:"public_id"`
	Slug               string     `json:"slug"`
	Type               string     `json:"type"`
	Title              string     `json:"title"`
	Subtitle           string     `json:"subtitle,omitempty"`
	Summary            string     `json:"summary,omitempty"`
	Description        string     `json:"description,omitempty"`
	SEODescription     string     `json:"seo_description,omitempty"`
	Thumbnail          string     `json:"thumbnail,omitempty"`
	Cover              string     `json:"cover,omitempty"`
	Icon               string     `json:"icon,omitempty"`
	DemoVideo          string     `json:"demo_video,omitempty"`
	DemoVideoSource    string     `json:"demo_video_source,omitempty"`
	DurationMinutes    *int       `json:"duration_minutes"`
	StartsAt           *time.Time `json:"starts_at"`
	EndsAt             *time.Time `json:"ends_at"`
	SalesEndAt         *time.Time `json:"sales_end_at"`
	Timezone           string     `json:"timezone"`
	SupportEnabled     bool       `json:"support_enabled"`
	CertificateEnabled bool       `json:"certificate_enabled"`
	Creator            Creator    `json:"creator"`
	Category           *Category  `json:"category,omitempty"`
	Price              PriceRange `json:"price"`
	Metrics            Metrics    `json:"metrics"`
	Tickets            []Ticket   `json:"tickets"`
	Speakers           []Speaker  `json:"speakers"`
	Location           *Location  `json:"location,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
	CanonicalPath      string     `json:"canonical_path"`
	internalID         string
}

type Ticket struct {
	PublicID            string     `json:"public_id"`
	Title               string     `json:"title"`
	Description         string     `json:"description,omitempty"`
	Options             any        `json:"options"`
	Icon                string     `json:"icon,omitempty"`
	PriceMinor          int64      `json:"price_minor"`
	EffectivePriceMinor int64      `json:"effective_price_minor"`
	Currency            string     `json:"currency"`
	Capacity            *int       `json:"capacity"`
	Available           *int       `json:"available"`
	RewardPoints        *int       `json:"reward_points"`
	DiscountPercent     *int       `json:"discount_percent"`
	DiscountStarts      *time.Time `json:"discount_starts_at"`
	DiscountEnds        *time.Time `json:"discount_ends_at"`
}

type Speaker struct {
	PublicID    string `json:"public_id"`
	Name        string `json:"name"`
	JobTitle    string `json:"job_title,omitempty"`
	Description string `json:"description,omitempty"`
	Image       string `json:"image,omitempty"`
	ExternalURL string `json:"external_url,omitempty"`
}

type Location struct {
	Address string `json:"address,omitempty"`
	ZipCode string `json:"zip_code,omitempty"`
}

type Page struct {
	Items []Event
	Page  PageMeta
}

type ReportCommand struct {
	EventID        string
	ReporterID     string
	Reason         string
	Message        string
	IdempotencyKey string
}

type ReportResult struct {
	PublicID string `json:"public_id"`
	Status   string `json:"status"`
	Reused   bool   `json:"reused"`
}

type Repository interface {
	List(context.Context, Query) (Page, error)
	Find(context.Context, string, string, string) (Event, error)
	Categories(context.Context, string, string) ([]Category, error)
	Report(context.Context, ReportCommand) (ReportResult, error)
	AuthoringOptions(context.Context, string) (AuthoringOptions, error)
	ListManaged(context.Context, ManagedQuery) (ManagedPage, error)
	FindManaged(context.Context, string, string, string, bool) (ManagedEvent, error)
	CreateManaged(context.Context, ManagedCommand) (ManagedMutation, error)
	UpdateManaged(context.Context, ManagedCommand) (ManagedMutation, error)
	SubmitManaged(context.Context, ManagedCommand) (ManagedMutation, error)
	ListModeration(context.Context, ModerationQuery) (ModerationPage, error)
	Moderate(context.Context, ModerationCommand) (ManagedMutation, error)
}
