package trendingcategories

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound            = errors.New("trending category not found")
	ErrVersionConflict     = errors.New("trending category version conflict")
	ErrIdempotencyConflict = errors.New("trending category idempotency conflict")
	ErrInvalidCategory     = errors.New("invalid learning category")
)

type TrendingCategory struct {
	PublicID     string    `json:"public_id"`
	LegacyID     int64     `json:"legacy_id"`
	CategoryID   string    `json:"category_id"`
	CategoryName string    `json:"category_title"`
	CategorySlug string    `json:"category_slug"`
	Icon         string    `json:"icon"`
	Color        string    `json:"color"`
	Version      int64     `json:"version"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type CategoryOption struct {
	PublicID string `json:"public_id"`
	LegacyID int64  `json:"legacy_id"`
	Title    string `json:"title"`
	Slug     string `json:"slug"`
	Enabled  bool   `json:"enabled"`
}

type Query struct {
	Search        string
	Locale        string
	Page, PerPage int
}
type PageMetadata struct {
	CurrentPage int `json:"current_page"`
	LastPage    int `json:"last_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
}
type Page struct {
	Items []TrendingCategory `json:"items"`
	Page  PageMetadata       `json:"pagination"`
}
type Input struct {
	CategoryID string `json:"category_id"`
	Icon       string `json:"icon"`
	Color      string `json:"color"`
}
type CreateCommand struct {
	ActorID, IdempotencyKey, Locale string
	Input                           Input
}
type UpdateCommand struct {
	ActorID, TrendID, IdempotencyKey, Locale string
	ExpectedVersion                          int64
	Input                                    Input
}
type DeleteCommand struct {
	ActorID, TrendID, IdempotencyKey string
	ExpectedVersion                  int64
}
type MutationReceipt struct {
	Trend  TrendingCategory `json:"trend"`
	Reused bool             `json:"reused,omitempty"`
}
type DeleteReceipt struct {
	TrendID string `json:"trend_id"`
	Reused  bool   `json:"reused,omitempty"`
}

type Repository interface {
	List(context.Context, Query) (Page, error)
	Find(context.Context, string, string) (TrendingCategory, error)
	CategoryOptions(context.Context, string) ([]CategoryOption, error)
	Create(context.Context, CreateCommand) (MutationReceipt, error)
	Update(context.Context, UpdateCommand) (MutationReceipt, error)
	Delete(context.Context, DeleteCommand) (DeleteReceipt, error)
}
