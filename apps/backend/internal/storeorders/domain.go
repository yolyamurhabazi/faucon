// Package storeorders administre les commandes de la boutique.
//
// Tranche T9 d'admin/store, la dernière du domaine à toucher l'argent. Elle
// corrige le défaut le plus grave du lot : la source exposait le
// remboursement en **GET** (`/admin/store/orders/{id}/refund`), sans garde
// contre le second appel. Deux requêtes remboursaient deux fois, et un simple
// préchargement de lien pouvait rembourser tout seul.
//
// Le remboursement lui-même n'est pas écrit ici : il vit dans le paquet
// `commerce`, avec le grand livre, car l'autorité financière ne se délègue
// pas. Ce paquet ne fait que l'exposer derrière une écriture explicite,
// versionnée et idempotente.
package storeorders

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound            = errors.New("store order not found")
	ErrIdempotencyConflict = errors.New("store order idempotency conflict")
	ErrInvalidInput        = errors.New("invalid store order input")
	ErrNotShippable        = errors.New("only a physical fulfillment carries a tracking code")
	ErrAlreadyRefunded     = errors.New("this order line has already been refunded")
	ErrRefundState         = errors.New("this order line cannot be refunded in its current state")
	ErrRefundExceedsOrder  = errors.New("the refund would exceed the order total")
)

// Line est une ligne de commande boutique telle que l'écran l'affiche : ce que
// la source appelait un `product_order`.
type Line struct {
	SaleID         string `json:"sale_id"`
	OrderID        string `json:"order_id"`
	OrderReference string `json:"order_reference"`
	OrderItemID    string `json:"order_item_id,omitempty"`
	FulfillmentID  string `json:"fulfillment_id,omitempty"`

	ProductID    string `json:"product_id"`
	ProductSlug  string `json:"product_slug"`
	ProductTitle string `json:"product_title,omitempty"`
	ProductType  string `json:"product_type"`

	SellerID      string `json:"seller_id"`
	SellerName    string `json:"seller_name,omitempty"`
	SellerIsStaff bool   `json:"seller_is_staff"`
	BuyerID       string `json:"buyer_id"`
	BuyerName     string `json:"buyer_name,omitempty"`

	Currency        string `json:"currency"`
	Quantity        int    `json:"quantity"`
	AmountMinor     int64  `json:"amount_minor"`
	DiscountMinor   int64  `json:"discount_minor"`
	TaxMinor        int64  `json:"tax_minor"`
	ShippingMinor   int64  `json:"shipping_minor"`
	CommissionMinor int64  `json:"commission_minor"`
	TotalMinor      int64  `json:"total_minor"`
	SellerNetMinor  int64  `json:"seller_net_minor"`

	SaleStatus        string `json:"sale_status"`
	FulfillmentKind   string `json:"fulfillment_kind,omitempty"`
	FulfillmentStatus string `json:"fulfillment_status,omitempty"`
	TrackingCode      string `json:"tracking_code,omitempty"`
	Restocked         bool   `json:"restocked"`
	BuyerMessage      string `json:"buyer_message,omitempty"`

	PaymentMethod string     `json:"payment_method"`
	SoldAt        time.Time  `json:"sold_at"`
	RefundedAt    *time.Time `json:"refunded_at,omitempty"`
	TrackingSetAt *time.Time `json:"tracking_code_set_at,omitempty"`
	// RefundedAmountMinor est ce qui a déjà été remboursé sur la commande
	// entière, pour que l'écran ne propose pas plus que le reste.
	OrderRefundedMinor int64 `json:"order_refunded_minor"`
	OrderTotalMinor    int64 `json:"order_total_minor"`
}

// Summary reprend les compteurs de l'entête de l'écran Laravel.
type Summary struct {
	Lines           int   `json:"lines"`
	Active          int   `json:"active"`
	Refunded        int   `json:"refunded"`
	PendingDelivery int   `json:"pending_delivery"`
	Shipped         int   `json:"shipped"`
	Delivered       int   `json:"delivered"`
	GrossMinor      int64 `json:"gross_minor"`
	RefundedMinor   int64 `json:"refunded_minor"`
	SellerNetMinor  int64 `json:"seller_net_minor"`
	CommissionMinor int64 `json:"commission_minor"`
}

// Invoice est la facture d'une ligne, telle que la source la rendait en HTML.
// La cible rend les données, le rendu appartenant à l'écran.
type Invoice struct {
	Line        Line      `json:"line"`
	IssuedAt    time.Time `json:"issued_at"`
	BuyerEmail  string    `json:"buyer_email,omitempty"`
	SellerEmail string    `json:"seller_email,omitempty"`
}

type Query struct {
	Search, Status, Delivery, Seller, Sort string
	From, To                               *time.Time
	InHouseOnly                            bool
	Page, PerPage                          int
}

type PageMetadata struct {
	CurrentPage int `json:"current_page"`
	LastPage    int `json:"last_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
}

type Page struct {
	Items   []Line       `json:"items"`
	Page    PageMetadata `json:"pagination"`
	Summary Summary      `json:"summary"`
}

type TrackingCommand struct {
	ActorID, SaleID, IdempotencyKey string
	TrackingCode                    string
}

type TrackingReceipt struct {
	Line   Line `json:"line"`
	Reused bool `json:"reused,omitempty"`
}

type RefundCommand struct {
	ActorID, SaleID, IdempotencyKey string
	Reason                          string
	Restock                         bool
}

// RefundReceipt reprend le reçu financier rendu par le paquet `commerce`.
type RefundReceipt struct {
	RefundID              string    `json:"refund_id"`
	SaleID                string    `json:"sale_id"`
	OrderID               string    `json:"order_id"`
	ReversalTransactionID string    `json:"reversal_transaction_id"`
	Currency              string    `json:"currency"`
	AmountMinor           int64     `json:"amount_minor"`
	SellerNetMinor        int64     `json:"seller_net_minor"`
	CommissionMinor       int64     `json:"commission_minor"`
	TaxMinor              int64     `json:"tax_minor"`
	Restocked             bool      `json:"restocked"`
	RefundedAt            time.Time `json:"refunded_at"`
}

type Repository interface {
	List(context.Context, Query) (Page, error)
	Export(context.Context, Query) ([]Line, error)
	Find(context.Context, string) (Line, error)
	Invoice(context.Context, string) (Invoice, error)
	SetTrackingCode(context.Context, TrackingCommand) (TrackingReceipt, error)
	Refund(context.Context, RefundCommand) (RefundReceipt, error)
}
