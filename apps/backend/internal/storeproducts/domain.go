// Package storeproducts administre les produits de la boutique.
//
// Tranche T8 d'admin/store, la plus large : la fiche produit elle-même, sa
// modération, ses FAQ, ses fichiers, ses médias, ses filtres et ses
// spécifications choisies.
//
// Trois défauts de la source sont corrigés ici.
//
// Le premier est une autorisation : `update` était gardée par
// `admin_store_delete_product`, de sorte que modifier un produit exigeait le
// droit de le supprimer, et que ce droit suffisait à tout réécrire.
//
// Le deuxième tient aux tris : `sales_*`, `income_*` et `inventory_*`
// joignaient `product_orders` en jointure interne, donc choisir un tri
// masquait silencieusement tout produit sans vente. Ici un tri ordonne, il ne
// filtre jamais.
//
// Le troisième est financier : la source rangeait un pourcentage et un montant
// fixe de commission dans la même colonne entière, le type seul disant
// comment la lire. La cible sépare les deux et la base interdit de renseigner
// les deux à la fois.
package storeproducts

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound             = errors.New("store product not found")
	ErrVersionConflict      = errors.New("store product version conflict")
	ErrIdempotencyConflict  = errors.New("store product idempotency conflict")
	ErrInvalidCategory      = errors.New("invalid store product category")
	ErrInvalidCreator       = errors.New("invalid store product creator")
	ErrInvalidInput         = errors.New("invalid store product input")
	ErrSlugTaken            = errors.New("store product slug already taken")
	ErrInvalidFilterOption  = errors.New("a filter option does not belong to the product category")
	ErrInvalidSpecification = errors.New("a specification does not belong to the product category")
	ErrProductSold          = errors.New("store product has already been sold")
	ErrFaqNotFound          = errors.New("store product faq not found")
	ErrFileNotFound         = errors.New("store product file not found")
)

// Translation porte le contenu rédactionnel d'un produit pour une langue.
type Translation struct {
	Locale         string `json:"locale"`
	Title          string `json:"title"`
	Summary        string `json:"summary,omitempty"`
	Description    string `json:"description,omitempty"`
	SEODescription string `json:"seo_description,omitempty"`
}

// Media distingue la vignette, les images et la vidéo de démonstration, que la
// source rangeait dans une seule table avec un discriminant.
type Media struct {
	PublicID string `json:"public_id"`
	Kind     string `json:"kind"`
	Path     string `json:"path"`
}

type FileEntry struct {
	PublicID string `json:"public_id"`
	LegacyID int64  `json:"legacy_id"`
	Order    int    `json:"display_order"`
	Title    string `json:"title,omitempty"`
}

type Faq struct {
	PublicID string `json:"public_id"`
	LegacyID int64  `json:"legacy_id"`
	Order    int    `json:"display_order"`
	Title    string `json:"title"`
	Answer   string `json:"answer"`
	Version  int64  `json:"version"`
}

type SelectedSpecification struct {
	PublicID        string   `json:"public_id"`
	SpecificationID string   `json:"specification_id"`
	Label           string   `json:"label,omitempty"`
	InputType       string   `json:"input_type"`
	Order           int      `json:"display_order"`
	Value           string   `json:"value,omitempty"`
	MultiValues     []string `json:"multi_values,omitempty"`
}

// Commission sépare ce que la source confondait : un pourcentage en points de
// base, ou un montant fixe en unités mineures.
type Commission struct {
	Kind        string `json:"kind"`
	BasisPoints *int   `json:"basis_points,omitempty"`
	FixedMinor  *int64 `json:"fixed_minor,omitempty"`
}

type Product struct {
	PublicID       string  `json:"public_id"`
	LegacyID       *int64  `json:"legacy_id,omitempty"`
	Slug           string  `json:"slug"`
	ProductType    string  `json:"product_type"`
	Status         string  `json:"status"`
	CreatorID      string  `json:"creator_id"`
	CreatorName    string  `json:"creator_name,omitempty"`
	CreatorIsStaff bool    `json:"creator_is_staff"`
	CategoryID     *string `json:"category_id,omitempty"`
	CategoryTitle  string  `json:"category_title,omitempty"`
	Title          string  `json:"title,omitempty"`

	Currency string `json:"currency"`
	// La colonne est NOT NULL avec 0 par défaut : un produit a toujours un
	// prix, nul tant qu'il n'est pas fixé.
	PriceMinor       int64      `json:"price_minor"`
	RewardPoints     *int64     `json:"reward_points,omitempty"`
	TaxBasisPoints   *int       `json:"tax_basis_points,omitempty"`
	Commission       Commission `json:"commission"`
	DeliveryFeeMinor *int64     `json:"delivery_fee_minor,omitempty"`
	DeliveryDays     *int       `json:"delivery_estimated_days,omitempty"`

	OrderingEnabled    bool `json:"ordering_enabled"`
	UnlimitedInventory bool `json:"unlimited_inventory"`
	Inventory          *int `json:"inventory,omitempty"`
	InventoryWarning   *int `json:"inventory_warning,omitempty"`
	SoldQuantity       int  `json:"sold_quantity"`
	// RemainingInventory est l'inventaire moins les ventes non remboursées,
	// nul quand l'inventaire est illimité.
	RemainingInventory *int   `json:"remaining_inventory,omitempty"`
	SalesCount         int    `json:"sales_count"`
	NetIncomeMinor     int64  `json:"net_income_minor"`
	Rating             string `json:"rating"`
	ReviewCount        int    `json:"review_count"`
	HasLiveDiscount    bool   `json:"has_live_discount"`

	MessageForReviewer string     `json:"message_for_reviewer,omitempty"`
	ModerationNote     string     `json:"moderation_note,omitempty"`
	ModeratedBy        *string    `json:"moderated_by,omitempty"`
	SubmittedAt        *time.Time `json:"submitted_at,omitempty"`
	PublishedAt        *time.Time `json:"published_at,omitempty"`
	InventoryUpdatedAt *time.Time `json:"inventory_updated_at,omitempty"`

	Version   int64     `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	// Détail, renseigné par Find seulement.
	Translations           []Translation           `json:"translations,omitempty"`
	Media                  []Media                 `json:"media,omitempty"`
	Files                  []FileEntry             `json:"files,omitempty"`
	Faqs                   []Faq                   `json:"faqs,omitempty"`
	FilterOptionIDs        []string                `json:"filter_option_ids,omitempty"`
	SelectedSpecifications []SelectedSpecification `json:"selected_specifications,omitempty"`
}

// Summary reprend les compteurs de l'entête de l'écran Laravel, sur
// l'ensemble du périmètre et non sur la page courante.
type Summary struct {
	Total            int   `json:"total"`
	Active           int   `json:"active"`
	Pending          int   `json:"pending"`
	Draft            int   `json:"draft"`
	Inactive         int   `json:"inactive"`
	PhysicalProducts int   `json:"physical_products"`
	VirtualProducts  int   `json:"virtual_products"`
	PhysicalSales    int   `json:"physical_sales"`
	VirtualSales     int   `json:"virtual_sales"`
	NetIncomeMinor   int64 `json:"net_income_minor"`
}

type Query struct {
	Search, CategoryID, Status, Sort, Creator, Locale string
	// InHouseOnly reproduit `/admin/store/in-house-products` : les produits
	// créés par un compte portant un rôle d'administration.
	InHouseOnly bool
	// Discounted est ce que la source appelait le tri `has_discount`, qui
	// filtrait au lieu de trier. Ici c'est un filtre, nommé comme tel.
	Discounted    bool
	Page, PerPage int
}

type PageMetadata struct {
	CurrentPage int `json:"current_page"`
	LastPage    int `json:"last_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
}

type Page struct {
	Items   []Product    `json:"items"`
	Page    PageMetadata `json:"pagination"`
	Summary Summary      `json:"summary"`
}

type CategoryOption struct {
	PublicID string  `json:"public_id"`
	ParentID *string `json:"parent_id,omitempty"`
	Title    string  `json:"title"`
	Slug     string  `json:"slug"`
	Enabled  bool    `json:"enabled"`
}

type CreatorOption struct {
	PublicID string `json:"public_id"`
	Name     string `json:"name"`
	IsStaff  bool   `json:"is_staff"`
}

type FormOptions struct {
	Categories []CategoryOption `json:"categories"`
	Creators   []CreatorOption  `json:"creators"`
	Currency   string           `json:"currency"`
}

// FilterOption et SpecificationOption alimentent les deux lectures que la
// source exposait en GET par catégorie.
type FilterOption struct {
	PublicID string `json:"public_id"`
	Title    string `json:"title"`
	Options  []struct {
		PublicID string `json:"public_id"`
		Title    string `json:"title"`
	} `json:"options"`
}

type SpecificationOption struct {
	PublicID    string `json:"public_id"`
	Label       string `json:"label"`
	InputType   string `json:"input_type"`
	MultiValues []struct {
		PublicID string `json:"public_id"`
		Label    string `json:"label"`
	} `json:"multi_values,omitempty"`
}

// CreateInput ne porte que ce que la source demandait à la création : le
// produit naît en attente, sans catégorie ni prix.
type CreateInput struct {
	CreatorID       string
	ProductType     string
	Slug            string
	Locale          string
	Title           string
	Summary         string
	Description     string
	SEODescription  string
	RewardPoints    *int64
	TaxBasisPoints  *int
	Commission      Commission
	OrderingEnabled bool
}

// UpdateInput porte la fiche complète. Les champs obligatoires de la source le
// restent : catégorie, inventaire, vignette et au moins une image.
type UpdateInput struct {
	CreatorID      string
	CategoryID     string
	ProductType    string
	Slug           string
	Status         string
	Locale         string
	Title          string
	Summary        string
	Description    string
	SEODescription string

	PriceMinor       *int64
	RewardPoints     *int64
	TaxBasisPoints   *int
	Commission       Commission
	DeliveryFeeMinor *int64
	DeliveryDays     *int

	OrderingEnabled    bool
	UnlimitedInventory bool
	Inventory          *int
	InventoryWarning   *int
	MessageForReviewer string

	Thumbnail       string
	Images          []string
	VideoDemo       string
	FilterOptionIDs []string
	Specifications  []SpecificationInput
}

type SpecificationInput struct {
	SpecificationID string   `json:"specification_id"`
	Value           string   `json:"value"`
	MultiValueIDs   []string `json:"multi_value_ids"`
}

type FaqInput struct {
	Order  int
	Title  string
	Answer string
	Locale string
}

type CreateCommand struct {
	ActorID, IdempotencyKey string
	Input                   CreateInput
}

type UpdateCommand struct {
	ActorID, ProductID, IdempotencyKey string
	ExpectedVersion                    int64
	Input                              UpdateInput
}

// ModerateCommand remplace les trois mutations GET `approve`, `reject` et
// `unpublish` par une seule écriture explicite.
type ModerateCommand struct {
	ActorID, ProductID, IdempotencyKey string
	ExpectedVersion                    int64
	Status                             string
	Note                               string
}

type DeleteCommand struct {
	ActorID, ProductID, IdempotencyKey string
	ExpectedVersion                    int64
}

type FaqCommand struct {
	ActorID, ProductID, FaqID, IdempotencyKey string
	ExpectedVersion                           int64
	Input                                     FaqInput
}

type FileCommand struct {
	ActorID, ProductID, FileID, IdempotencyKey string
}

type MutationReceipt struct {
	Product Product `json:"product"`
	Reused  bool    `json:"reused,omitempty"`
}

type FaqReceipt struct {
	Faq    Faq  `json:"faq"`
	Reused bool `json:"reused,omitempty"`
}

type DeleteReceipt struct {
	ProductID string `json:"product_id"`
	Reused    bool   `json:"reused,omitempty"`
}

type ChildDeleteReceipt struct {
	ProductID string `json:"product_id"`
	ChildID   string `json:"child_id"`
	Reused    bool   `json:"reused,omitempty"`
}

var ErrExportTooLarge = errors.New("store product export is too large")

type Repository interface {
	List(context.Context, Query) (Page, error)
	Export(context.Context, Query) ([]Product, error)
	Find(context.Context, string, string) (Product, error)
	FormOptions(context.Context, string) (FormOptions, error)
	CategoryFilters(context.Context, string, string) ([]FilterOption, error)
	CategorySpecifications(context.Context, string, string) ([]SpecificationOption, error)
	Create(context.Context, CreateCommand) (MutationReceipt, error)
	Update(context.Context, UpdateCommand) (MutationReceipt, error)
	Moderate(context.Context, ModerateCommand) (MutationReceipt, error)
	Delete(context.Context, DeleteCommand) (DeleteReceipt, error)
	SaveFaq(context.Context, FaqCommand) (FaqReceipt, error)
	DeleteFaq(context.Context, FaqCommand) (ChildDeleteReceipt, error)
	DeleteFile(context.Context, FileCommand) (ChildDeleteReceipt, error)
}
