package store

import (
	"context"
	"errors"
	"time"
)

const (
	defaultPageSize = 12
	maximumPageSize = 48
)

var (
	ErrNotFound            = errors.New("store product not found")
	ErrSlugConflict        = errors.New("store product slug already exists")
	ErrIdempotencyConflict = errors.New("store product idempotency conflict")
	ErrInvalidState        = errors.New("store product state transition is invalid")
	ErrFileNotFound        = errors.New("store product file not found")
	ErrFileConflict        = errors.New("store product file already exists")
	ErrFileInvalid         = errors.New("store product file is invalid")
	ErrFileTooLarge        = errors.New("store product file is too large")
	ErrFileUnavailable     = errors.New("store product file is unavailable")
)

type CatalogQuery struct {
	Search       string
	Category     string
	ProductType  string
	Pricing      string
	Availability string
	Sort         string
	Locale       string
	Page         int
	PerPage      int
}

type PageMetadata struct {
	CurrentPage int `json:"current_page"`
	LastPage    int `json:"last_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
}

type CatalogPage struct {
	Items []Product
	Page  PageMetadata
}

type Seller struct {
	PublicID    string `json:"public_id"`
	DisplayName string `json:"display_name"`
	Username    string `json:"username,omitempty"`
}

type Category struct {
	PublicID     string `json:"public_id"`
	Slug         string `json:"slug"`
	Title        string `json:"title"`
	Subtitle     string `json:"subtitle,omitempty"`
	Icon         string `json:"icon,omitempty"`
	ProductCount int    `json:"product_count"`
}

type Media struct {
	PublicID     string `json:"public_id"`
	Type         string `json:"type"`
	Path         string `json:"path"`
	DisplayOrder int    `json:"display_order"`
}

type Product struct {
	PublicID              string    `json:"public_id"`
	Slug                  string    `json:"slug"`
	Type                  string    `json:"type"`
	Title                 string    `json:"title"`
	Summary               string    `json:"summary,omitempty"`
	Description           string    `json:"description,omitempty"`
	SEODescription        string    `json:"seo_description,omitempty"`
	Thumbnail             string    `json:"thumbnail,omitempty"`
	Currency              string    `json:"currency"`
	PriceMinor            int64     `json:"price_minor"`
	RewardPoints          *int64    `json:"reward_points,omitempty"`
	UnlimitedInventory    bool      `json:"unlimited_inventory"`
	AvailableQuantity     *int      `json:"available_quantity,omitempty"`
	InStock               bool      `json:"in_stock"`
	DeliveryFeeMinor      *int64    `json:"delivery_fee_minor,omitempty"`
	DeliveryEstimatedDays *int      `json:"delivery_estimated_days,omitempty"`
	Rating                float64   `json:"rating"`
	ReviewCount           int       `json:"review_count"`
	SalesCount            int       `json:"sales_count"`
	Seller                Seller    `json:"seller"`
	Category              *Category `json:"category,omitempty"`
	Media                 []Media   `json:"media,omitempty"`
	CreatedAt             time.Time `json:"created_at"`
	UpdatedAt             time.Time `json:"updated_at"`
	CanonicalPath         string    `json:"canonical_path"`
	Status                string    `json:"status,omitempty"`
	OrderingEnabled       bool      `json:"ordering_enabled,omitempty"`
	Inventory             *int      `json:"inventory,omitempty"`
	InventoryWarning      *int      `json:"inventory_warning,omitempty"`
	SubmittedAt           string    `json:"submitted_at,omitempty"`
	PublishedAt           string    `json:"published_at,omitempty"`
	ModerationNote        string    `json:"moderation_note,omitempty"`
	FileCount             int       `json:"file_count,omitempty"`
}

type ProductFile struct {
	PublicID     string    `json:"public_id"`
	ProductID    string    `json:"product_public_id"`
	Title        string    `json:"title"`
	Description  string    `json:"description,omitempty"`
	FileKind     string    `json:"file_kind"`
	OriginalName string    `json:"original_name"`
	MIMEType     string    `json:"mime_type"`
	SizeBytes    int64     `json:"size_bytes"`
	OnlineViewer bool      `json:"online_viewer"`
	ScanStatus   string    `json:"scan_status"`
	Status       string    `json:"status"`
	DisplayOrder int       `json:"display_order"`
	DownloadPath string    `json:"download_path,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	StorageDisk  string    `json:"-"`
	StoragePath  string    `json:"-"`
	Extension    string    `json:"-"`
	Checksum     string    `json:"-"`
}

type ProductFileInput struct {
	Locale       string
	Title        string
	Description  string
	FileKind     string
	OnlineViewer bool
	Status       string
	OriginalName string
	StorageDisk  string
	StoragePath  string
	MIMEType     string
	Extension    string
	Checksum     string
	SizeBytes    int64
	ScanStatus   string
}

type ProductFileMetadataInput struct {
	Locale       string `json:"locale"`
	Title        string `json:"title"`
	Description  string `json:"description"`
	FileKind     string `json:"file_kind"`
	OnlineViewer bool   `json:"online_viewer"`
	Status       string `json:"status"`
	DisplayOrder int    `json:"display_order"`
}

type ProductFileMutationResult struct {
	File   ProductFile `json:"file"`
	Reused bool        `json:"reused,omitempty"`
}

type ProductFileDownload struct {
	ProductFile
	EntitlementID string
}

type ManagementQuery struct {
	OwnerID, Status, Search, Locale string
	Page, PerPage                   int
}

type ManagementPage struct {
	Items []Product
	Page  PageMetadata
}

type ProductInput struct {
	Locale                string `json:"locale"`
	Title                 string `json:"title"`
	Slug                  string `json:"slug"`
	Summary               string `json:"summary"`
	Description           string `json:"description"`
	SEODescription        string `json:"seo_description"`
	CategoryID            string `json:"category_id,omitempty"`
	Type                  string `json:"type"`
	Currency              string `json:"currency"`
	PriceMinor            int64  `json:"price_minor"`
	UnlimitedInventory    bool   `json:"unlimited_inventory"`
	Inventory             *int   `json:"inventory,omitempty"`
	InventoryWarning      *int   `json:"inventory_warning,omitempty"`
	DeliveryFeeMinor      *int64 `json:"delivery_fee_minor,omitempty"`
	DeliveryEstimatedDays *int   `json:"delivery_estimated_days,omitempty"`
	TaxBasisPoints        *int   `json:"tax_basis_points,omitempty"`
	OrderingEnabled       bool   `json:"ordering_enabled"`
	Thumbnail             string `json:"thumbnail"`
}

type ModerationInput struct {
	Decision string `json:"decision"`
	Note     string `json:"note"`
}

type MutationResult struct {
	Product Product `json:"product"`
	Reused  bool    `json:"reused,omitempty"`
}

type Repository interface {
	List(context.Context, CatalogQuery) (CatalogPage, error)
	FindPublic(context.Context, string, string) (Product, error)
	Categories(context.Context, string) ([]Category, error)
}

type ManagementRepository interface {
	Repository
	ListOwned(context.Context, ManagementQuery) (ManagementPage, error)
	ListForModeration(context.Context, ManagementQuery) (ManagementPage, error)
	CreateOwned(context.Context, string, string, ProductInput) (MutationResult, error)
	UpdateOwned(context.Context, string, string, string, ProductInput) (MutationResult, error)
	SubmitOwned(context.Context, string, string, string) (MutationResult, error)
	Moderate(context.Context, string, string, string, ModerationInput) (MutationResult, error)
	ListOwnedFiles(context.Context, string, string, string) ([]ProductFile, error)
	CreateOwnedFile(context.Context, string, string, string, ProductFileInput) (ProductFileMutationResult, error)
	UpdateOwnedFile(context.Context, string, string, string, string, ProductFileMetadataInput) (ProductFileMutationResult, error)
	DeleteOwnedFile(context.Context, string, string, string, string) (ProductFileMutationResult, error)
	GetAuthorizedFile(context.Context, string, string, string) (ProductFileDownload, error)
	RecordDownload(context.Context, string, ProductFileDownload) error
}
