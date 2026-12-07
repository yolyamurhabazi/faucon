package productbadgeadministration

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound            = errors.New("product badge not found")
	ErrContentNotFound     = errors.New("product badge content not found")
	ErrTargetNotFound      = errors.New("product badge target not found")
	ErrDuplicateContent    = errors.New("product badge content already exists")
	ErrVersionConflict     = errors.New("product badge version conflict")
	ErrIdempotencyConflict = errors.New("product badge idempotency conflict")
)

var ContentTypes = []string{"course", "bundle", "product", "blog_article", "upcoming_course", "event"}

type Badge struct {
	PublicID       string     `json:"public_id"`
	Title          string     `json:"title"`
	Icon           string     `json:"icon,omitempty"`
	Color          string     `json:"color"`
	Background     string     `json:"background"`
	Enabled        bool       `json:"enabled"`
	Active         bool       `json:"active"`
	StartsAt       *time.Time `json:"starts_at,omitempty"`
	EndsAt         *time.Time `json:"ends_at,omitempty"`
	Version        int64      `json:"version"`
	ContentCount   int        `json:"content_count"`
	TranslationFor string     `json:"translation_locale"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	Contents       []Content  `json:"contents,omitempty"`
}

type Content struct {
	PublicID  string    `json:"public_id"`
	Type      string    `json:"type"`
	TargetID  string    `json:"target_public_id"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"created_at"`
}

type Option struct {
	PublicID string `json:"public_id"`
	Title    string `json:"title"`
	Status   string `json:"status"`
}

type Query struct {
	Search, Locale string
	Enabled        *bool
	Page, PerPage  int
}
type PageMetadata struct {
	CurrentPage int `json:"current_page"`
	LastPage    int `json:"last_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
}
type Page struct {
	Items []Badge
	Page  PageMetadata
}

type BadgeInput struct {
	Title, Icon, Color, Background, Locale string
	Enabled                                bool
	StartsAt, EndsAt                       *time.Time
}
type CreateCommand struct {
	ActorID, IdempotencyKey string
	Input                   BadgeInput
}
type UpdateCommand struct {
	ActorID, BadgeID, IdempotencyKey string
	ExpectedVersion                  int64
	Input                            BadgeInput
}
type DeleteCommand struct {
	ActorID, BadgeID, IdempotencyKey string
	ExpectedVersion                  int64
}
type ContentCommand struct{ ActorID, BadgeID, IdempotencyKey, Type, TargetID string }
type DeleteContentCommand struct{ ActorID, BadgeID, ContentID, IdempotencyKey string }

type MutationReceipt struct {
	Badge  Badge `json:"badge"`
	Reused bool  `json:"reused,omitempty"`
}
type DeleteReceipt struct {
	BadgeID string `json:"badge_id"`
	Reused  bool   `json:"reused,omitempty"`
}
type ContentReceipt struct {
	Content Content `json:"content"`
	Reused  bool    `json:"reused,omitempty"`
}
type DeleteContentReceipt struct {
	ContentID string `json:"content_id"`
	BadgeID   string `json:"badge_id"`
	Reused    bool   `json:"reused,omitempty"`
}

type Repository interface {
	List(context.Context, Query) (Page, error)
	Find(context.Context, string, string) (Badge, error)
	Create(context.Context, CreateCommand) (MutationReceipt, error)
	Update(context.Context, UpdateCommand) (MutationReceipt, error)
	Delete(context.Context, DeleteCommand) (DeleteReceipt, error)
	Options(context.Context, string, string, string) ([]Option, error)
	AddContent(context.Context, ContentCommand) (ContentReceipt, error)
	DeleteContent(context.Context, DeleteContentCommand) (DeleteContentReceipt, error)
}
