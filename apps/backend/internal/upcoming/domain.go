package upcoming

import (
	"context"
	"errors"
	"time"
)

var ErrNotFound = errors.New("upcoming course not found")

const (
	defaultPageSize = 9
	maximumPageSize = 48
)

type Query struct {
	Search   string
	Category string
	Type     string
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

type Person struct {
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

type AssignedCourse struct {
	PublicID string `json:"public_id"`
	Slug     string `json:"slug"`
	Title    string `json:"title"`
}

type Features struct {
	Support      bool `json:"support"`
	Certificate  bool `json:"certificate"`
	Quizzes      bool `json:"quizzes"`
	Downloadable bool `json:"downloadable"`
	Forum        bool `json:"forum"`
	Assignments  bool `json:"assignments"`
}

type UpcomingCourse struct {
	PublicID        string          `json:"public_id"`
	Slug            string          `json:"slug"`
	Type            string          `json:"type"`
	Title           string          `json:"title"`
	Summary         string          `json:"summary,omitempty"`
	Description     string          `json:"description,omitempty"`
	SEODescription  string          `json:"seo_description,omitempty"`
	Thumbnail       string          `json:"thumbnail,omitempty"`
	CoverImage      string          `json:"cover_image,omitempty"`
	DemoVideo       string          `json:"demo_video,omitempty"`
	DemoVideoSource string          `json:"demo_video_source,omitempty"`
	PublishAt       *time.Time      `json:"publish_at,omitempty"`
	Timezone        string          `json:"timezone,omitempty"`
	Points          int             `json:"points"`
	Capacity        *int            `json:"capacity,omitempty"`
	PriceMinor      int64           `json:"price_minor"`
	Currency        string          `json:"currency"`
	DurationMinutes *int            `json:"duration_minutes,omitempty"`
	SectionsCount   *int            `json:"sections_count,omitempty"`
	PartsCount      *int            `json:"parts_count,omitempty"`
	PlannedProgress *float64        `json:"planned_progress_percent,omitempty"`
	Features        Features        `json:"features"`
	Teacher         Person          `json:"teacher"`
	Creator         Person          `json:"creator"`
	Category        *Category       `json:"category,omitempty"`
	AssignedCourse  *AssignedCourse `json:"assigned_course,omitempty"`
	FollowersCount  int             `json:"followers_count"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
	CanonicalPath   string          `json:"canonical_path"`
	internalID      string
}

type Page struct {
	Items []UpcomingCourse
	Page  PageMeta
}

type Repository interface {
	List(context.Context, Query) (Page, error)
	Find(context.Context, string, string, string) (UpcomingCourse, error)
}
