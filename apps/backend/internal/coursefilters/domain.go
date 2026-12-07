package coursefilters

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound            = errors.New("course filter not found")
	ErrVersionConflict     = errors.New("course filter version conflict")
	ErrIdempotencyConflict = errors.New("course filter idempotency conflict")
	ErrInvalidCategory     = errors.New("invalid course filter category")
	ErrInvalidOption       = errors.New("invalid course filter option")
	ErrFilterInUse         = errors.New("course filter is in use")
)

type Option struct {
	PublicID     string `json:"public_id"`
	LegacyID     int64  `json:"legacy_id"`
	DisplayOrder int    `json:"display_order"`
	Title        string `json:"title"`
	UsageCount   int    `json:"usage_count"`
}

type Filter struct {
	PublicID      string    `json:"public_id"`
	LegacyID      int64     `json:"legacy_id"`
	CategoryID    string    `json:"category_id"`
	CategoryTitle string    `json:"category_title"`
	CategorySlug  string    `json:"category_slug"`
	Locale        string    `json:"locale"`
	Title         string    `json:"title"`
	Version       int64     `json:"version"`
	OptionCount   int       `json:"option_count"`
	UsageCount    int       `json:"usage_count"`
	Options       []Option  `json:"options"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type CategoryOption struct {
	PublicID string `json:"public_id"`
	LegacyID int64  `json:"legacy_id"`
	Title    string `json:"title"`
	Slug     string `json:"slug"`
	Enabled  bool   `json:"enabled"`
}

type OptionInput struct {
	PublicID string `json:"public_id,omitempty"`
	Title    string `json:"title"`
}

type Input struct {
	CategoryID string
	Locale     string
	Title      string
	Options    []OptionInput
}

type Query struct {
	Search, CategoryID, Locale string
	Page, PerPage              int
}

type PageMetadata struct {
	CurrentPage int `json:"current_page"`
	LastPage    int `json:"last_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
}

type Page struct {
	Items []Filter     `json:"items"`
	Page  PageMetadata `json:"pagination"`
}

type CreateCommand struct {
	ActorID, IdempotencyKey string
	Input                   Input
}
type UpdateCommand struct {
	ActorID, FilterID, IdempotencyKey string
	ExpectedVersion                   int64
	Input                             Input
}
type DeleteCommand struct {
	ActorID, FilterID, IdempotencyKey string
	ExpectedVersion                   int64
}
type MutationReceipt struct {
	Filter Filter `json:"filter"`
	Reused bool   `json:"reused,omitempty"`
}
type DeleteReceipt struct {
	FilterID string `json:"filter_id"`
	Reused   bool   `json:"reused,omitempty"`
}

type Repository interface {
	List(context.Context, Query) (Page, error)
	Find(context.Context, string, string) (Filter, error)
	CategoryOptions(context.Context, string) ([]CategoryOption, error)
	Create(context.Context, CreateCommand) (MutationReceipt, error)
	Update(context.Context, UpdateCommand) (MutationReceipt, error)
	Delete(context.Context, DeleteCommand) (DeleteReceipt, error)
}
