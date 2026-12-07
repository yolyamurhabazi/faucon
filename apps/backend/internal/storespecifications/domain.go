package storespecifications

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound            = errors.New("store specification not found")
	ErrVersionConflict     = errors.New("store specification version conflict")
	ErrIdempotencyConflict = errors.New("store specification idempotency conflict")
	ErrInvalidCategory     = errors.New("invalid store specification category")
	ErrInvalidMultiValue   = errors.New("invalid store specification value")
	ErrSpecificationInUse  = errors.New("store specification is in use")
	ErrInputTypeMismatch   = errors.New("store specification input type does not match its values")
)

// Les deux seuls types d'entrée que Laravel acceptait.
const (
	InputTextarea   = "textarea"
	InputMultiValue = "multi_value"
)

type MultiValue struct {
	PublicID     string `json:"public_id"`
	LegacyID     int64  `json:"legacy_id"`
	DisplayOrder int    `json:"display_order"`
	Title        string `json:"title"`
	UsageCount   int    `json:"usage_count"`
}

type CategoryRef struct {
	PublicID string `json:"public_id"`
	LegacyID int64  `json:"legacy_id"`
	Title    string `json:"title"`
	Slug     string `json:"slug"`
}

type Specification struct {
	PublicID        string        `json:"public_id"`
	LegacyID        int64         `json:"legacy_id"`
	InputType       string        `json:"input_type"`
	Locale          string        `json:"locale"`
	Title           string        `json:"title"`
	Version         int64         `json:"version"`
	CategoryCount   int           `json:"category_count"`
	MultiValueCount int           `json:"multi_value_count"`
	UsageCount      int           `json:"usage_count"`
	Categories      []CategoryRef `json:"categories"`
	MultiValues     []MultiValue  `json:"multi_values"`
	CreatedAt       time.Time     `json:"created_at"`
	UpdatedAt       time.Time     `json:"updated_at"`
}

type CategoryOption struct {
	PublicID string `json:"public_id"`
	LegacyID int64  `json:"legacy_id"`
	ParentID string `json:"parent_id,omitempty"`
	Title    string `json:"title"`
	Slug     string `json:"slug"`
	Enabled  bool   `json:"enabled"`
}

type MultiValueInput struct {
	PublicID string `json:"public_id,omitempty"`
	Title    string `json:"title"`
}

type Input struct {
	InputType   string
	Locale      string
	Title       string
	CategoryIDs []string
	MultiValues []MultiValueInput
}

type Query struct {
	Search, CategoryID, InputType, Locale string
	Page, PerPage                         int
}

type PageMetadata struct {
	CurrentPage int `json:"current_page"`
	LastPage    int `json:"last_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
}

type Page struct {
	Items []Specification `json:"items"`
	Page  PageMetadata    `json:"pagination"`
}

type CreateCommand struct {
	ActorID, IdempotencyKey string
	Input                   Input
}

type UpdateCommand struct {
	ActorID, SpecificationID, IdempotencyKey string
	ExpectedVersion                          int64
	Input                                    Input
}

type DeleteCommand struct {
	ActorID, SpecificationID, IdempotencyKey string
	ExpectedVersion                          int64
}

type MutationReceipt struct {
	Specification Specification `json:"specification"`
	Reused        bool          `json:"reused,omitempty"`
}

type DeleteReceipt struct {
	SpecificationID string `json:"specification_id"`
	Reused          bool   `json:"reused,omitempty"`
}

type Repository interface {
	List(context.Context, Query) (Page, error)
	Find(context.Context, string, string) (Specification, error)
	CategoryOptions(context.Context, string) ([]CategoryOption, error)
	Create(context.Context, CreateCommand) (MutationReceipt, error)
	Update(context.Context, UpdateCommand) (MutationReceipt, error)
	Delete(context.Context, DeleteCommand) (DeleteReceipt, error)
}
