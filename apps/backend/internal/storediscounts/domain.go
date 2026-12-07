// Package storediscounts administre les remises produits de la boutique.
//
// Tranche T7 d'admin/store. Une remise est un pourcentage appliqué à un
// produit sur une fenêtre de temps, avec un plafond d'utilisations optionnel.
// Elle porte donc un invariant financier : deux remises actives ne peuvent
// pas se chevaucher sur le même produit, sans quoi le prix affiché en vitrine
// dépendrait de l'ordre de lecture. Laravel ne vérifiait cette règle qu'à la
// création ; la base la fait désormais respecter par une contrainte
// d'exclusion, et ce paquet la traduit en erreur métier.
package storediscounts

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound            = errors.New("store discount not found")
	ErrVersionConflict     = errors.New("store discount version conflict")
	ErrIdempotencyConflict = errors.New("store discount idempotency conflict")
	ErrInvalidProduct      = errors.New("invalid store discount product")
	ErrInvalidWindow       = errors.New("invalid store discount window")
	ErrActiveOverlap       = errors.New("product already carries an active discount over this window")
	ErrDiscountConsumed    = errors.New("store discount has already been consumed by a sale")
)

// Discount expose une remise telle que l'écran l'affiche. Le pourcentage est
// un entier : aucun flottant n'intervient dans un calcul de prix.
type Discount struct {
	PublicID     string `json:"public_id"`
	LegacyID     int64  `json:"legacy_id"`
	ProductID    string `json:"product_id"`
	ProductSlug  string `json:"product_slug"`
	ProductTitle string `json:"product_title,omitempty"`
	SellerName   string `json:"seller_name,omitempty"`
	Currency     string `json:"currency"`
	PriceMinor   int64  `json:"price_minor"`
	// DiscountedPriceMinor est calculé en unités mineures entières, par
	// troncature, jamais en flottant : c'est le prix que la vitrine applique.
	DiscountedPriceMinor int64     `json:"discounted_price_minor"`
	Name                 string    `json:"name,omitempty"`
	Percent              int       `json:"percent"`
	UsageCap             *int      `json:"usage_cap,omitempty"`
	UsageCount           int       `json:"usage_count"`
	RemainingUses        *int      `json:"remaining_uses,omitempty"`
	Status               string    `json:"status"`
	StartsAt             time.Time `json:"starts_at"`
	EndsAt               time.Time `json:"ends_at"`
	// Live dit si la remise s'applique à cet instant : active, dans sa
	// fenêtre, et son plafond non épuisé. C'est exactement ce que la vitrine
	// consulte, et ce que Laravel recalculait à chaque affichage.
	Live      bool      `json:"live"`
	Version   int64     `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Summary porte les totaux de la boutique, pas de la page courante.
type Summary struct {
	Total             int `json:"total"`
	Live              int `json:"live"`
	Scheduled         int `json:"scheduled"`
	Expired           int `json:"expired"`
	Inactive          int `json:"inactive"`
	DiscountedProduct int `json:"discounted_products"`
}

// ProductOption alimente la liste de choix du formulaire.
type ProductOption struct {
	PublicID       string `json:"public_id"`
	LegacyID       *int64 `json:"legacy_id,omitempty"`
	Slug           string `json:"slug"`
	Title          string `json:"title,omitempty"`
	Currency       string `json:"currency"`
	PriceMinor     int64  `json:"price_minor"`
	Status         string `json:"status"`
	ActiveDiscount bool   `json:"active_discount"`
}

type Input struct {
	ProductID string
	Name      string
	Percent   int
	UsageCap  *int
	Status    string
	StartsAt  time.Time
	EndsAt    time.Time
}

type Query struct {
	Search, Status, Product, Sort string
	From, To                      *time.Time
	Page, PerPage                 int
}

type PageMetadata struct {
	CurrentPage int `json:"current_page"`
	LastPage    int `json:"last_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
}

type Page struct {
	Items   []Discount   `json:"items"`
	Page    PageMetadata `json:"pagination"`
	Summary Summary      `json:"summary"`
}

type CreateCommand struct {
	ActorID, IdempotencyKey string
	Input                   Input
}

type UpdateCommand struct {
	ActorID, DiscountID, IdempotencyKey string
	ExpectedVersion                     int64
	Input                               Input
}

type DeleteCommand struct {
	ActorID, DiscountID, IdempotencyKey string
	ExpectedVersion                     int64
}

type MutationReceipt struct {
	Discount Discount `json:"discount"`
	Reused   bool     `json:"reused,omitempty"`
}

type DeleteReceipt struct {
	DiscountID string `json:"discount_id"`
	ProductID  string `json:"product_id"`
	Reused     bool   `json:"reused,omitempty"`
}

type Repository interface {
	List(context.Context, Query) (Page, error)
	Find(context.Context, string) (Discount, error)
	ProductOptions(context.Context, string) ([]ProductOption, error)
	Create(context.Context, CreateCommand) (MutationReceipt, error)
	Update(context.Context, UpdateCommand) (MutationReceipt, error)
	Delete(context.Context, DeleteCommand) (DeleteReceipt, error)
}
