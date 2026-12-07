package storehighlights

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound            = errors.New("store highlight not found")
	ErrVersionConflict     = errors.New("store highlight version conflict")
	ErrIdempotencyConflict = errors.New("store highlight idempotency conflict")
	ErrInvalidCategory     = errors.New("invalid store category")
	ErrDuplicateCategory   = errors.New("category already highlighted for this placement")
)

// Placement sépare les deux emplacements que Laravel portait dans deux tables
// jumelles : la vitrine éditoriale et les têtes de gondole.
type Placement string

const (
	PlacementFeatured Placement = "featured"
	PlacementTop      Placement = "top"
)

func (placement Placement) Valid() bool {
	return placement == PlacementFeatured || placement == PlacementTop
}

type Highlight struct {
	PublicID      string    `json:"public_id"`
	LegacyID      int64     `json:"legacy_id"`
	Placement     Placement `json:"placement"`
	CategoryID    string    `json:"category_id"`
	CategoryTitle string    `json:"category_title"`
	CategorySlug  string    `json:"category_slug"`
	Image         string    `json:"image"`
	DisplayOrder  int       `json:"display_order"`
	Version       int64     `json:"version"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type CategoryOption struct {
	PublicID    string `json:"public_id"`
	LegacyID    int64  `json:"legacy_id"`
	Title       string `json:"title"`
	Slug        string `json:"slug"`
	Enabled     bool   `json:"enabled"`
	ParentID    string `json:"parent_id,omitempty"`
	Highlighted bool   `json:"highlighted"`
}

type Input struct {
	CategoryID   string
	Image        string
	DisplayOrder int
}

type Query struct {
	Placement      Placement
	Search, Locale string
	Page, PerPage  int
}

type PageMetadata struct {
	CurrentPage int `json:"current_page"`
	LastPage    int `json:"last_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
}

type Page struct {
	Items []Highlight  `json:"items"`
	Page  PageMetadata `json:"pagination"`
}

type CreateCommand struct {
	ActorID, IdempotencyKey, Locale string
	Placement                       Placement
	Input                           Input
}

type UpdateCommand struct {
	ActorID, HighlightID, IdempotencyKey, Locale string
	Placement                                    Placement
	ExpectedVersion                              int64
	Input                                        Input
}

type DeleteCommand struct {
	ActorID, HighlightID, IdempotencyKey string
	Placement                            Placement
	ExpectedVersion                      int64
}

type MutationReceipt struct {
	Highlight Highlight `json:"highlight"`
	Reused    bool      `json:"reused,omitempty"`
}

type DeleteReceipt struct {
	HighlightID string `json:"highlight_id"`
	Reused      bool   `json:"reused,omitempty"`
}

type Repository interface {
	List(context.Context, Query) (Page, error)
	Find(context.Context, Placement, string, string) (Highlight, error)
	CategoryOptions(context.Context, Placement, string) ([]CategoryOption, error)
	Create(context.Context, CreateCommand) (MutationReceipt, error)
	Update(context.Context, UpdateCommand) (MutationReceipt, error)
	Delete(context.Context, DeleteCommand) (DeleteReceipt, error)
}
