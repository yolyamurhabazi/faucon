package regions

import (
	"context"
	"errors"
	"time"
)

var (
	ErrAdminNotFound            = errors.New("region not found")
	ErrAdminVersionConflict     = errors.New("region version conflict")
	ErrAdminInvalidHierarchy    = errors.New("invalid region hierarchy")
	ErrAdminRegionInUse         = errors.New("region is in use")
	ErrAdminIdempotencyConflict = errors.New("region idempotency conflict")
)

var RegionTypes = []string{"country", "province", "city", "district"}

type AdminRegion struct {
	PublicID      string    `json:"public_id"`
	LegacyID      *int64    `json:"legacy_id,omitempty"`
	Type          string    `json:"type"`
	Title         string    `json:"title"`
	CountryID     string    `json:"country_id,omitempty"`
	CountryTitle  string    `json:"country_title,omitempty"`
	ProvinceID    string    `json:"province_id,omitempty"`
	ProvinceTitle string    `json:"province_title,omitempty"`
	CityID        string    `json:"city_id,omitempty"`
	CityTitle     string    `json:"city_title,omitempty"`
	Latitude      *float64  `json:"latitude,omitempty"`
	Longitude     *float64  `json:"longitude,omitempty"`
	Version       int64     `json:"version"`
	ChildCount    int       `json:"child_count"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type AdminQuery struct {
	Type, Search  string
	Page, PerPage int
}

type AdminPageMetadata struct {
	CurrentPage int `json:"current_page"`
	LastPage    int `json:"last_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
}

type AdminPage struct {
	Items []AdminRegion
	Page  AdminPageMetadata
}

type AdminRegionInput struct {
	Type, Title, CountryID, ProvinceID, CityID string
	Latitude, Longitude                        float64
}

type AdminCreateCommand struct {
	ActorID, IdempotencyKey string
	Input                   AdminRegionInput
}

type AdminUpdateCommand struct {
	ActorID, RegionID, IdempotencyKey string
	ExpectedVersion                   int64
	Input                             AdminRegionInput
}

type AdminDeleteCommand struct {
	ActorID, RegionID, IdempotencyKey string
	ExpectedVersion                   int64
}

type AdminMutationReceipt struct {
	Region AdminRegion `json:"region"`
	Reused bool        `json:"reused,omitempty"`
}

type AdminDeleteReceipt struct {
	RegionID string `json:"region_id"`
	Reused   bool   `json:"reused,omitempty"`
}

type AdminRepository interface {
	ListAdmin(context.Context, AdminQuery) (AdminPage, error)
	FindAdmin(context.Context, string) (AdminRegion, error)
	CreateAdmin(context.Context, AdminCreateCommand) (AdminMutationReceipt, error)
	UpdateAdmin(context.Context, AdminUpdateCommand) (AdminMutationReceipt, error)
	DeleteAdmin(context.Context, AdminDeleteCommand) (AdminDeleteReceipt, error)
}
