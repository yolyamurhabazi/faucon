package tagadministration

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound            = errors.New("tag not found")
	ErrVersionConflict     = errors.New("tag version conflict")
	ErrIdempotencyConflict = errors.New("tag idempotency conflict")
	ErrTagInUse            = errors.New("tag is in use")
)

type Tag struct {
	PublicID   string    `json:"public_id"`
	LegacyID   int64     `json:"legacy_id"`
	Title      string    `json:"title"`
	Version    int64     `json:"version"`
	UsageCount int       `json:"usage_count"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type Query struct {
	Search        string
	Page, PerPage int
}
type PageMetadata struct {
	CurrentPage int `json:"current_page"`
	LastPage    int `json:"last_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
}
type Page struct {
	Items []Tag        `json:"items"`
	Page  PageMetadata `json:"pagination"`
}
type CreateCommand struct{ ActorID, IdempotencyKey, Title string }
type UpdateCommand struct {
	ActorID, TagID, IdempotencyKey, Title string
	ExpectedVersion                       int64
}
type DeleteCommand struct {
	ActorID, TagID, IdempotencyKey string
	ExpectedVersion                int64
}
type MutationReceipt struct {
	Tag    Tag  `json:"tag"`
	Reused bool `json:"reused,omitempty"`
}
type DeleteReceipt struct {
	TagID  string `json:"tag_id"`
	Reused bool   `json:"reused,omitempty"`
}

type Repository interface {
	List(context.Context, Query) (Page, error)
	Find(context.Context, string) (Tag, error)
	Create(context.Context, CreateCommand) (MutationReceipt, error)
	Update(context.Context, UpdateCommand) (MutationReceipt, error)
	Delete(context.Context, DeleteCommand) (DeleteReceipt, error)
}
