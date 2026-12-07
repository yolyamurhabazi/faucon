// Package storesettings administre les réglages de la boutique et la
// sélection des produits mis en avant.
//
// Tranche T11 d'admin/store, la dernière du domaine. La source rangeait ses
// dix réglages dans une seule valeur JSON d'une ligne de `settings`,
// dupliquée par langue : rien n'était typé, un pourcentage et un booléen
// partageaient le même sac de chaînes, et une clé mal orthographiée était
// silencieusement ignorée. Ici chaque réglage est une colonne typée et bornée.
package storesettings

import (
	"context"
	"errors"
	"time"
)

var (
	ErrVersionConflict     = errors.New("store settings version conflict")
	ErrIdempotencyConflict = errors.New("store settings idempotency conflict")
	ErrInvalidInput        = errors.New("invalid store settings")
	ErrInvalidProduct      = errors.New("invalid featured product")
)

// Settings expose les dix réglages de la source, typés. Les taux sont en
// points de base, comme partout ailleurs dans le schéma : la source stockait
// des pourcentages entiers, ce qui interdisait toute commission fractionnaire.
type Settings struct {
	StorefrontEnabled             bool   `json:"storefront_enabled"`
	VirtualCommissionBasisPoints  int    `json:"virtual_commission_basis_points"`
	PhysicalCommissionBasisPoints int    `json:"physical_commission_basis_points"`
	TaxBasisPoints                int    `json:"tax_basis_points"`
	AllowVirtualProducts          bool   `json:"allow_virtual_products"`
	AllowPhysicalProducts         bool   `json:"allow_physical_products"`
	ShippingTrackingURL           string `json:"shipping_tracking_url,omitempty"`
	ShowAddressInCart             bool   `json:"show_address_in_cart"`
	AddressIsOptional             bool   `json:"address_is_optional"`
	ReviewsEnabled                bool   `json:"reviews_enabled"`

	Version   int64     `json:"version"`
	UpdatedBy string    `json:"updated_by,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}

// FeaturedProduct est un produit mis en avant, à sa position.
type FeaturedProduct struct {
	PublicID     string `json:"public_id"`
	DisplayOrder int    `json:"display_order"`
	Slug         string `json:"slug"`
	Title        string `json:"title,omitempty"`
	Status       string `json:"status"`
	Currency     string `json:"currency"`
	PriceMinor   int64  `json:"price_minor"`
}

// ProductOption alimente la liste de choix. Seul un produit publié peut être
// mis en avant : la source offrait tous les produits, brouillons compris.
type ProductOption struct {
	PublicID   string `json:"public_id"`
	Slug       string `json:"slug"`
	Title      string `json:"title,omitempty"`
	Status     string `json:"status"`
	Currency   string `json:"currency"`
	PriceMinor int64  `json:"price_minor"`
	Featured   bool   `json:"featured"`
}

type Workspace struct {
	Settings Settings          `json:"settings"`
	Featured []FeaturedProduct `json:"featured_products"`
}

type FeaturedWorkspace struct {
	Featured []FeaturedProduct `json:"featured_products"`
	Options  []ProductOption   `json:"product_options"`
}

type Input struct {
	StorefrontEnabled             bool
	VirtualCommissionBasisPoints  int
	PhysicalCommissionBasisPoints int
	TaxBasisPoints                int
	AllowVirtualProducts          bool
	AllowPhysicalProducts         bool
	ShippingTrackingURL           string
	ShowAddressInCart             bool
	AddressIsOptional             bool
	ReviewsEnabled                bool
}

type UpdateCommand struct {
	ActorID, IdempotencyKey string
	ExpectedVersion         int64
	Input                   Input
}

type FeatureCommand struct {
	ActorID, IdempotencyKey string
	// ProductIDs est la liste ordonnée voulue : elle remplace la précédente.
	ProductIDs []string
}

type SettingsReceipt struct {
	Settings Settings `json:"settings"`
	Reused   bool     `json:"reused,omitempty"`
}

type FeaturedReceipt struct {
	Featured []FeaturedProduct `json:"featured_products"`
	Reused   bool              `json:"reused,omitempty"`
}

type Repository interface {
	Read(context.Context) (Workspace, error)
	Featured(context.Context, string) (FeaturedWorkspace, error)
	Update(context.Context, UpdateCommand) (SettingsReceipt, error)
	SetFeatured(context.Context, FeatureCommand) (FeaturedReceipt, error)
}
