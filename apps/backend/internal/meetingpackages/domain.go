package meetingpackages

import (
	"context"
	"errors"
	"time"
)

var (
	ErrIdempotencyConflict = errors.New("meeting package idempotency conflict")
	ErrNotFound            = errors.New("meeting package not found")
	ErrAlreadySold         = errors.New("meeting package already sold")
	ErrSaleNotFound        = errors.New("meeting package sale not found")
	ErrSessionNotFound     = errors.New("meeting package session not found")
	ErrInvalidTransition   = errors.New("meeting package session transition is invalid")
	ErrAccessUnavailable   = errors.New("meeting package session access unavailable")
)

type Package struct {
	PublicID               string `json:"public_id"`
	Title                  string `json:"title"`
	Locale                 string `json:"locale"`
	IconURL                string `json:"icon_url,omitempty"`
	DurationQuantity       int    `json:"duration_quantity"`
	DurationUnit           string `json:"duration_unit"`
	SessionCount           int    `json:"session_count"`
	SessionDurationMinutes int    `json:"session_duration_minutes"`
	Currency               string `json:"currency"`
	PriceMinor             *int64 `json:"price_minor,omitempty"`
	DiscountPercent        *int   `json:"discount_percent,omitempty"`
	DiscountedPriceMinor   *int64 `json:"discounted_price_minor,omitempty"`
	Enabled                bool   `json:"enabled"`
	SalesCount             int    `json:"sales_count"`
	CreatedAt              string `json:"created_at"`
	UpdatedAt              string `json:"updated_at"`
}

type Summary struct {
	Total         int `json:"total"`
	Enabled       int `json:"enabled"`
	TotalSales    int `json:"total_sales"`
	TotalSessions int `json:"total_sessions"`
}

type Workspace struct {
	Items   []Package `json:"items"`
	Summary Summary   `json:"summary"`
}

type CatalogQuery struct {
	Locale   string
	Search   string
	Pricing  string
	Sort     string
	ViewerID string
	Page     int
	PerPage  int
}

type CatalogCreator struct {
	PublicID   string `json:"public_id"`
	Name       string `json:"name"`
	Username   string `json:"username,omitempty"`
	AvatarURL  string `json:"avatar_url,omitempty"`
	ProfileURL string `json:"profile_url,omitempty"`
}

type CatalogPackage struct {
	PublicID               string         `json:"public_id"`
	Title                  string         `json:"title"`
	IconURL                string         `json:"icon_url,omitempty"`
	Creator                CatalogCreator `json:"creator"`
	DurationQuantity       int            `json:"duration_quantity"`
	DurationUnit           string         `json:"duration_unit"`
	SessionCount           int            `json:"session_count"`
	SessionDurationMinutes int            `json:"session_duration_minutes"`
	Currency               string         `json:"currency"`
	PriceMinor             int64          `json:"price_minor"`
	OriginalPriceMinor     int64          `json:"original_price_minor"`
	DiscountPercent        int            `json:"discount_percent"`
	SalesCount             int            `json:"sales_count"`
	CreatedAt              string         `json:"created_at"`
}

type CatalogPage struct {
	Items   []CatalogPackage `json:"items"`
	Current int              `json:"current_page"`
	Last    int              `json:"last_page"`
	PerPage int              `json:"per_page"`
	Total   int              `json:"total"`
}

const (
	SoldView      = "sold"
	PurchasedView = "purchased"
)

type SalesQuery struct {
	AccountID string
	View      string
	Locale    string
	Search    string
	Status    string
	PackageID string
	From      *time.Time
	To        *time.Time
	Sort      string
	Page      int
	PerPage   int
}

type Counterpart struct {
	PublicID   string `json:"public_id"`
	Name       string `json:"name"`
	AvatarURL  string `json:"avatar_url,omitempty"`
	ProfileURL string `json:"profile_url,omitempty"`
}

type PackageSale struct {
	PublicID               string      `json:"public_id"`
	PackagePublicID        string      `json:"package_public_id"`
	PackageTitle           string      `json:"package_title"`
	Counterpart            Counterpart `json:"counterpart"`
	SessionCount           int         `json:"session_count"`
	FinishedSessions       int         `json:"finished_sessions"`
	ScheduledSessions      int         `json:"scheduled_sessions"`
	UnscheduledSessions    int         `json:"unscheduled_sessions"`
	SessionDurationMinutes int         `json:"session_duration_minutes"`
	Currency               string      `json:"currency"`
	PaidAmountMinor        *int64      `json:"paid_amount_minor,omitempty"`
	PaidAt                 string      `json:"paid_at"`
	ExpiresAt              string      `json:"expires_at"`
	Status                 string      `json:"status"`
	SessionsURL            string      `json:"sessions_url"`
}

type SalesSummary struct {
	Total                int    `json:"total"`
	Open                 int    `json:"open"`
	Finished             int    `json:"finished"`
	PaidTotalMinor       int64  `json:"paid_total_minor"`
	Currency             string `json:"currency"`
	TotalDurationMinutes int    `json:"total_duration_minutes"`
}

type SalesPage struct {
	Current int `json:"current"`
	PerPage int `json:"per_page"`
	Total   int `json:"total"`
	Last    int `json:"last"`
}

type SalesWorkspace struct {
	View    string        `json:"view"`
	Items   []PackageSale `json:"items"`
	Summary SalesSummary  `json:"summary"`
	Page    SalesPage     `json:"page"`
}

type SessionCapabilities struct {
	CanSchedule        bool `json:"can_schedule"`
	CanConfigureAccess bool `json:"can_configure_access"`
	CanJoin            bool `json:"can_join"`
	CanFinish          bool `json:"can_finish"`
}

type PackageSession struct {
	PublicID         string              `json:"public_id"`
	SequenceNumber   int                 `json:"sequence_number"`
	ScheduledAt      string              `json:"scheduled_at,omitempty"`
	DurationMinutes  int                 `json:"duration_minutes"`
	Provider         string              `json:"provider,omitempty"`
	Status           string              `json:"status"`
	AccessConfigured bool                `json:"access_configured"`
	FinishedAt       string              `json:"finished_at,omitempty"`
	Capabilities     SessionCapabilities `json:"capabilities"`
}

type SessionWorkspace struct {
	View       string           `json:"view"`
	Sale       PackageSale      `json:"sale"`
	Sessions   []PackageSession `json:"sessions"`
	ServerTime string           `json:"server_time"`
}

type SessionAccess struct {
	SessionPublicID string `json:"session_public_id"`
	Link            string `json:"link"`
	Password        string `json:"password,omitempty"`
	ConfiguredAt    string `json:"configured_at"`
}

type ScheduleSessionCommand struct {
	ActorID        string
	SaleID         string
	SessionID      string
	IdempotencyKey string
	ScheduledAt    time.Time
}

type ConfigureSessionAccessCommand struct {
	ActorID        string
	SaleID         string
	SessionID      string
	IdempotencyKey string
	Link           string
	Password       string
}

type FinishSessionCommand struct {
	ActorID        string
	View           string
	SaleID         string
	SessionID      string
	IdempotencyKey string
}

type SessionMutationResult struct {
	Session PackageSession `json:"session"`
	Reused  bool           `json:"reused"`
}

type UpsertCommand struct {
	ActorID                string
	IdempotencyKey         string
	PackageID              string
	Locale                 string
	Title                  string
	IconPath               string
	DurationQuantity       int
	DurationUnit           string
	SessionCount           int
	SessionDurationMinutes int
	Currency               string
	PriceMinor             *int64
	DiscountPercent        *int
	Enabled                bool
}

type DeleteCommand struct {
	ActorID        string
	IdempotencyKey string
	PackageID      string
}

type MutationResult struct {
	Package *Package `json:"package,omitempty"`
	Deleted bool     `json:"deleted,omitempty"`
	Reused  bool     `json:"reused"`
}

type Repository interface {
	Catalog(context.Context, CatalogQuery) (CatalogPage, error)
	List(context.Context, string, string) (Workspace, error)
	ListSales(context.Context, SalesQuery) (SalesWorkspace, error)
	ListSessions(context.Context, string, string, string, string) (SessionWorkspace, error)
	SessionAccess(context.Context, string, string, string, string) (SessionAccess, error)
	ScheduleSession(context.Context, ScheduleSessionCommand) (SessionMutationResult, error)
	ConfigureSessionAccess(context.Context, ConfigureSessionAccessCommand) (SessionMutationResult, error)
	FinishSession(context.Context, FinishSessionCommand) (SessionMutationResult, error)
	Create(context.Context, UpsertCommand) (MutationResult, error)
	Update(context.Context, UpsertCommand) (MutationResult, error)
	Delete(context.Context, DeleteCommand) (MutationResult, error)
}
