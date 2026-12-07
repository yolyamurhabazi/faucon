package bundles

import (
	"context"
	"errors"
	"time"
)

var ErrNotFound = errors.New("bundle not found")

const (
	defaultPageSize = 12
	maximumPageSize = 48
)

type Query struct {
	Search      string
	Category    string
	Pricing     string
	Certificate bool
	Sort        string
	Locale      string
	ViewerID    string
	Page        int
	PerPage     int
}

type PageMeta struct {
	CurrentPage int `json:"current_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
	LastPage    int `json:"last_page"`
}

type Teacher struct {
	PublicID    string `json:"public_id"`
	DisplayName string `json:"display_name"`
	Username    string `json:"username,omitempty"`
	Avatar      string `json:"avatar,omitempty"`
}

type Category struct {
	PublicID string `json:"public_id"`
	Slug     string `json:"slug"`
	Title    string `json:"title"`
}

type Course struct {
	PublicID        string `json:"public_id"`
	Slug            string `json:"slug"`
	Title           string `json:"title"`
	Summary         string `json:"summary,omitempty"`
	Thumbnail       string `json:"thumbnail,omitempty"`
	DurationMinutes int    `json:"duration_minutes"`
	PriceMinor      int64  `json:"price_minor"`
	Currency        string `json:"currency"`
	DisplayOrder    int    `json:"display_order"`
}

type Metrics struct {
	Courses         int `json:"courses"`
	DurationMinutes int `json:"duration_minutes"`
}

type Bundle struct {
	PublicID          string    `json:"public_id"`
	Slug              string    `json:"slug"`
	Title             string    `json:"title"`
	Summary           string    `json:"summary,omitempty"`
	Description       string    `json:"description,omitempty"`
	SEODescription    string    `json:"seo_description,omitempty"`
	Thumbnail         string    `json:"thumbnail,omitempty"`
	CoverImage        string    `json:"cover_image,omitempty"`
	DemoVideo         string    `json:"demo_video,omitempty"`
	DemoVideoSource   string    `json:"demo_video_source,omitempty"`
	PriceMinor        int64     `json:"price_minor"`
	CoursesPriceMinor int64     `json:"courses_price_minor"`
	Currency          string    `json:"currency"`
	Certificate       bool      `json:"certificate"`
	Subscription      bool      `json:"subscription"`
	AccessDays        *int      `json:"access_days,omitempty"`
	Points            int       `json:"points"`
	Teacher           Teacher   `json:"teacher"`
	Category          *Category `json:"category,omitempty"`
	Metrics           Metrics   `json:"metrics"`
	Courses           []Course  `json:"courses"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
	CanonicalPath     string    `json:"canonical_path"`
	internalID        string
}

type Page struct {
	Items []Bundle
	Page  PageMeta
}

type Repository interface {
	List(context.Context, Query) (Page, error)
	Find(context.Context, string, string, string) (Bundle, error)
}
