package storereviews

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound            = errors.New("store review not found")
	ErrVersionConflict     = errors.New("store review version conflict")
	ErrIdempotencyConflict = errors.New("store review idempotency conflict")
	ErrInvalidStatus       = errors.New("invalid store review status")
)

const (
	StatusPending = "pending"
	StatusActive  = "active"
)

// Review est un avis d'acheteur. L'administration le modère, elle ne l'écrit
// jamais : seul l'auteur produit le contenu.
type Review struct {
	PublicID        string     `json:"public_id"`
	LegacyID        int64      `json:"legacy_id"`
	ProductID       string     `json:"product_id"`
	ProductSlug     string     `json:"product_slug"`
	ProductTitle    string     `json:"product_title"`
	AuthorID        string     `json:"author_id"`
	AuthorName      string     `json:"author_name"`
	ProductQuality  int        `json:"product_quality"`
	PurchaseWorth   int        `json:"purchase_worth"`
	DeliveryQuality int        `json:"delivery_quality"`
	SellerQuality   int        `json:"seller_quality"`
	Rating          float64    `json:"rating"`
	Body            string     `json:"body,omitempty"`
	Status          string     `json:"status"`
	Version         int64      `json:"version"`
	ModeratorName   string     `json:"moderator_name,omitempty"`
	ModeratedAt     *time.Time `json:"moderated_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// Summary reprend les quatre compteurs que l'écran Laravel affichait en tête.
type Summary struct {
	Total                 int     `json:"total"`
	Published             int     `json:"published"`
	Pending               int     `json:"pending"`
	AverageRating         float64 `json:"average_rating"`
	ProductsWithoutReview int     `json:"products_without_review"`
}

type Query struct {
	Search, Status, ProductID string
	From, To                  string
	Page, PerPage             int
}

type PageMetadata struct {
	CurrentPage int `json:"current_page"`
	LastPage    int `json:"last_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
}

type Page struct {
	Items   []Review     `json:"items"`
	Page    PageMetadata `json:"pagination"`
	Summary Summary      `json:"summary"`
}

type ModerateCommand struct {
	ActorID, ReviewID, IdempotencyKey string
	ExpectedVersion                   int64
	Status                            string
}

type DeleteCommand struct {
	ActorID, ReviewID, IdempotencyKey string
	ExpectedVersion                   int64
}

type MutationReceipt struct {
	Review Review `json:"review"`
	Reused bool   `json:"reused,omitempty"`
}

type DeleteReceipt struct {
	ReviewID  string `json:"review_id"`
	ProductID string `json:"product_id"`
	Reused    bool   `json:"reused,omitempty"`
}

type Repository interface {
	List(context.Context, Query) (Page, error)
	Find(context.Context, string) (Review, error)
	Moderate(context.Context, ModerateCommand) (MutationReceipt, error)
	Delete(context.Context, DeleteCommand) (DeleteReceipt, error)
}
