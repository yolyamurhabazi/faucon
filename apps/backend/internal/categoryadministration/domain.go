package categoryadministration

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound            = errors.New("category not found")
	ErrVersionConflict     = errors.New("category version conflict")
	ErrIdempotencyConflict = errors.New("category idempotency conflict")
	ErrDuplicateSlug       = errors.New("category slug already exists")
	ErrInvalidParent       = errors.New("invalid category parent")
	ErrCategoryInUse       = errors.New("category is in use")
)

type Category struct {
	PublicID      string    `json:"public_id"`
	LegacyID      int64     `json:"legacy_id"`
	ParentID      string    `json:"parent_id,omitempty"`
	ParentTitle   string    `json:"parent_title,omitempty"`
	Slug          string    `json:"slug"`
	Enabled       bool      `json:"enabled"`
	DisplayOrder  int       `json:"display_order"`
	Icon          string    `json:"icon,omitempty"`
	SecondaryIcon string    `json:"secondary_icon,omitempty"`
	CoverImage    string    `json:"cover_image,omitempty"`
	OverlayImage  string    `json:"overlay_image,omitempty"`
	Locale        string    `json:"locale"`
	Title         string    `json:"title"`
	Subtitle      string    `json:"subtitle,omitempty"`
	SEOTitle      string    `json:"seo_title,omitempty"`
	SEOContent    string    `json:"seo_content,omitempty"`
	Version       int64     `json:"version"`
	ChildCount    int       `json:"child_count"`
	UsageCount    int       `json:"usage_count"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type Input struct {
	ParentID      string
	Slug          string
	Enabled       bool
	DisplayOrder  int
	Icon          string
	SecondaryIcon string
	CoverImage    string
	OverlayImage  string
	Locale        string
	Title         string
	Subtitle      string
	SEOTitle      string
	SEOContent    string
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
	Items []Category   `json:"items"`
	Page  PageMetadata `json:"pagination"`
}

type CreateCommand struct {
	ActorID, IdempotencyKey string
	Input                   Input
}
type UpdateCommand struct {
	ActorID, CategoryID, IdempotencyKey string
	ExpectedVersion                     int64
	Input                               Input
}
type DeleteCommand struct {
	ActorID, CategoryID, IdempotencyKey string
	ExpectedVersion                     int64
}
type MutationReceipt struct {
	Category Category `json:"category"`
	Reused   bool     `json:"reused,omitempty"`
}
type DeleteReceipt struct {
	CategoryID string `json:"category_id"`
	Reused     bool   `json:"reused,omitempty"`
}

type Repository interface {
	List(context.Context, Query) (Page, error)
	Find(context.Context, string, string) (Category, error)
	ParentOptions(context.Context, string) ([]Category, error)
	Create(context.Context, CreateCommand) (MutationReceipt, error)
	Update(context.Context, UpdateCommand) (MutationReceipt, error)
	Delete(context.Context, DeleteCommand) (DeleteReceipt, error)
}
