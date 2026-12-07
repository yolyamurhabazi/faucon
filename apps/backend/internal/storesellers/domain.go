// Package storesellers expose la liste des vendeurs de la boutique.
//
// Tranche T10 d'admin/store. Elle est en lecture seule : aucune écriture, donc
// aucune version optimiste ni clé d'idempotence. Le compte lui-même est
// administré par la tranche des comptes utilisateurs.
package storesellers

import (
	"context"
	"time"
)

// Seller agrège ce que l'écran Laravel affichait, en unités mineures pour les
// montants, jamais en flottant.
type Seller struct {
	PublicID string `json:"public_id"`
	// Un compte né nativement n'a pas d'identifiant hérité : la colonne
	// identity.accounts.legacy_id est nullable, le champ l'est donc aussi.
	LegacyID           *int64     `json:"legacy_id,omitempty"`
	DisplayName        string     `json:"display_name"`
	Status             string     `json:"status"`
	Banned             bool       `json:"banned"`
	Roles              []string   `json:"roles"`
	Groups             []string   `json:"groups"`
	ProductsTotal      int        `json:"products_total"`
	VirtualProducts    int        `json:"virtual_products"`
	PhysicalProducts   int        `json:"physical_products"`
	PublishedProducts  int        `json:"published_products"`
	PendingDeliveries  int        `json:"pending_deliveries"`
	Currency           string     `json:"currency,omitempty"`
	NetSalesMinor      int64      `json:"net_sales_minor"`
	VirtualSalesMinor  int64      `json:"virtual_sales_minor"`
	PhysicalSalesMinor int64      `json:"physical_sales_minor"`
	RefundedSalesMinor int64      `json:"refunded_sales_minor"`
	SalesCount         int        `json:"sales_count"`
	LastSaleAt         *time.Time `json:"last_sale_at,omitempty"`
	FirstProductAt     *time.Time `json:"first_product_at,omitempty"`
}

// Summary donne les totaux de la boutique, pas de la page.
type Summary struct {
	Sellers            int   `json:"sellers"`
	Products           int   `json:"products"`
	PendingDeliveries  int   `json:"pending_deliveries"`
	NetSalesMinor      int64 `json:"net_sales_minor"`
	RefundedSalesMinor int64 `json:"refunded_sales_minor"`
}

type Query struct {
	Search, Role, Group string
	Page, PerPage       int
}

type PageMetadata struct {
	CurrentPage int `json:"current_page"`
	LastPage    int `json:"last_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
}

type Page struct {
	Items   []Seller     `json:"items"`
	Page    PageMetadata `json:"pagination"`
	Summary Summary      `json:"summary"`
}

type Filters struct {
	Roles  []Option `json:"roles"`
	Groups []Option `json:"groups"`
}

type Option struct {
	PublicID string `json:"public_id,omitempty"`
	Code     string `json:"code"`
	Label    string `json:"label"`
	Sellers  int    `json:"sellers"`
}

type Repository interface {
	List(context.Context, Query) (Page, error)
	Filters(context.Context) (Filters, error)
}
