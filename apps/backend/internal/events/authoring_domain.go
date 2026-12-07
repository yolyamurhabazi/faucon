package events

import (
	"errors"
	"time"
)

var (
	ErrManagedNotFound       = errors.New("managed event not found")
	ErrManagedLocked         = errors.New("managed event is locked")
	ErrManagedIncomplete     = errors.New("managed event is incomplete")
	ErrManagedCategory       = errors.New("managed event category not found")
	ErrManagedIdempotency    = errors.New("managed event idempotency conflict")
	ErrModerationState       = errors.New("event moderation state conflict")
	ErrManagedEconomicLocked = errors.New("event economic configuration is locked")
)

type AuthoringCategory struct {
	PublicID string `json:"public_id"`
	Title    string `json:"title"`
}

type AuthoringOptions struct {
	Categories []AuthoringCategory `json:"categories"`
	Currencies []string            `json:"currencies"`
	Types      []string            `json:"types"`
	Timezones  []string            `json:"timezones"`
}

type ManagedTicket struct {
	PublicID        string     `json:"public_id"`
	Title           string     `json:"title"`
	Description     string     `json:"description,omitempty"`
	Options         []string   `json:"options"`
	Icon            string     `json:"icon,omitempty"`
	PriceMinor      int64      `json:"price_minor"`
	Currency        string     `json:"currency"`
	Capacity        *int       `json:"capacity,omitempty"`
	RewardPoints    *int       `json:"reward_points,omitempty"`
	DiscountPercent *int       `json:"discount_percent,omitempty"`
	DiscountStarts  *time.Time `json:"discount_starts_at,omitempty"`
	DiscountEnds    *time.Time `json:"discount_ends_at,omitempty"`
	Enabled         bool       `json:"enabled"`
	DisplayOrder    int        `json:"display_order"`
}

type ManagedSpeaker struct {
	PublicID     string `json:"public_id"`
	Name         string `json:"name"`
	JobTitle     string `json:"job_title,omitempty"`
	Description  string `json:"description,omitempty"`
	Image        string `json:"image,omitempty"`
	ExternalURL  string `json:"external_url,omitempty"`
	Enabled      bool   `json:"enabled"`
	DisplayOrder int    `json:"display_order"`
}

type ManagedLocation struct {
	Address string `json:"address,omitempty"`
	ZipCode string `json:"zip_code,omitempty"`
}

type ManagedEvent struct {
	PublicID           string             `json:"public_id"`
	Slug               string             `json:"slug"`
	Status             string             `json:"status"`
	Type               string             `json:"type"`
	Title              string             `json:"title"`
	Subtitle           string             `json:"subtitle,omitempty"`
	Summary            string             `json:"summary,omitempty"`
	Description        string             `json:"description,omitempty"`
	SEODescription     string             `json:"seo_description,omitempty"`
	Category           *AuthoringCategory `json:"category,omitempty"`
	Thumbnail          string             `json:"thumbnail,omitempty"`
	Cover              string             `json:"cover,omitempty"`
	DemoVideo          string             `json:"demo_video,omitempty"`
	DemoVideoSource    string             `json:"demo_video_source,omitempty"`
	Capacity           *int               `json:"capacity,omitempty"`
	PurchaseLimit      *int               `json:"purchase_limit,omitempty"`
	DurationMinutes    *int               `json:"duration_minutes,omitempty"`
	StartsAt           *time.Time         `json:"starts_at,omitempty"`
	EndsAt             *time.Time         `json:"ends_at,omitempty"`
	SalesEndAt         *time.Time         `json:"sales_end_at,omitempty"`
	Timezone           string             `json:"timezone"`
	Private            bool               `json:"private"`
	CountdownEnabled   bool               `json:"countdown_enabled"`
	CountdownReference string             `json:"countdown_reference,omitempty"`
	Support            bool               `json:"support"`
	Certificate        bool               `json:"certificate"`
	Currency           string             `json:"currency"`
	ReviewerMessage    string             `json:"reviewer_message,omitempty"`
	Tickets            []ManagedTicket    `json:"tickets"`
	Speakers           []ManagedSpeaker   `json:"speakers"`
	Location           *ManagedLocation   `json:"location,omitempty"`
	SalesCount         int64              `json:"sales_count"`
	CanEdit            bool               `json:"can_edit"`
	CanSubmit          bool               `json:"can_submit"`
	EditorPath         string             `json:"editor_path"`
	PublicPath         string             `json:"public_path"`
	SubmittedAt        *time.Time         `json:"submitted_at,omitempty"`
	PublishedAt        *time.Time         `json:"published_at,omitempty"`
	CreatedAt          time.Time          `json:"created_at"`
	UpdatedAt          time.Time          `json:"updated_at"`
}

type ManagedTicketInput struct {
	Title           string     `json:"title"`
	Description     string     `json:"description"`
	Options         []string   `json:"options"`
	Icon            string     `json:"icon"`
	PriceMinor      int64      `json:"price_minor"`
	Currency        string     `json:"currency"`
	Capacity        *int       `json:"capacity"`
	RewardPoints    *int       `json:"reward_points"`
	DiscountPercent *int       `json:"discount_percent"`
	DiscountStarts  *time.Time `json:"discount_starts_at"`
	DiscountEnds    *time.Time `json:"discount_ends_at"`
	Enabled         bool       `json:"enabled"`
}

type ManagedSpeakerInput struct {
	Name        string `json:"name"`
	JobTitle    string `json:"job_title"`
	Description string `json:"description"`
	Image       string `json:"image"`
	ExternalURL string `json:"external_url"`
	Enabled     bool   `json:"enabled"`
}

type ManagedEventInput struct {
	Type               string                `json:"type"`
	Title              string                `json:"title"`
	Subtitle           string                `json:"subtitle"`
	Summary            string                `json:"summary"`
	Description        string                `json:"description"`
	SEODescription     string                `json:"seo_description"`
	CategoryID         string                `json:"category_id"`
	Thumbnail          string                `json:"thumbnail"`
	Cover              string                `json:"cover"`
	DemoVideo          string                `json:"demo_video"`
	DemoVideoSource    string                `json:"demo_video_source"`
	Capacity           *int                  `json:"capacity"`
	PurchaseLimit      *int                  `json:"purchase_limit"`
	DurationMinutes    *int                  `json:"duration_minutes"`
	StartsAt           *time.Time            `json:"starts_at"`
	EndsAt             *time.Time            `json:"ends_at"`
	SalesEndAt         *time.Time            `json:"sales_end_at"`
	Timezone           string                `json:"timezone"`
	Private            bool                  `json:"private"`
	CountdownEnabled   bool                  `json:"countdown_enabled"`
	CountdownReference string                `json:"countdown_reference"`
	Support            bool                  `json:"support"`
	Certificate        bool                  `json:"certificate"`
	Currency           string                `json:"currency"`
	Tickets            []ManagedTicketInput  `json:"tickets"`
	Speakers           []ManagedSpeakerInput `json:"speakers"`
	Location           *ManagedLocation      `json:"location"`
}

type ManagedCommand struct {
	ActorID        string
	Identifier     string
	IdempotencyKey string
	Locale         string
	CanManageAll   bool
	Input          ManagedEventInput
}

type ManagedMutation struct {
	Event  ManagedEvent `json:"event"`
	Reused bool         `json:"reused"`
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
	Items []ManagedEvent `json:"items"`
	Page  PageMeta       `json:"pagination"`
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
