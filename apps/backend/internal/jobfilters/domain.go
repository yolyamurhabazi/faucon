// Package jobfilters administre les filtres par catégorie d'offres d'emploi.
//
// Tranche J4 d'admin/jobs. Un filtre appartient à une catégorie, porte un
// titre par langue, et une liste ordonnée d'options. Le formulaire pose la
// liste entière, comme dans la source : une option absente de l'envoi est
// retirée — mais seulement si aucune offre ne la coche.
//
// Trois défauts de la source sont corrigés ici.
//
// La suppression était silencieuse et destructrice. `job_selected_filter_options`
// référence les options en `ON DELETE CASCADE` : supprimer un filtre, ou
// seulement retirer une option de la liste, effaçait les choix de toutes les
// offres concernées sans le dire. La cible refuse en 409.
//
// Une option sans titre était ignorée, donc supprimée, sans un mot :
// `if (!empty($filterOption['title']))` sautait la ligne, et la ligne absente
// de la liste conservée était effacée juste après. La cible refuse l'envoi.
//
// Le titre d'une option n'était pas validé, alors que celui du filtre exigeait
// trois caractères au moins et deux cent cinquante-cinq au plus.
//
// S'y ajoute une invariante que la source n'avait nulle part : une offre ne
// peut cocher qu'une option d'un filtre attaché à sa propre catégorie, ou à
// la catégorie parente. Un déclencheur de la base la garantit.
package jobfilters

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound            = errors.New("job category filter not found")
	ErrVersionConflict     = errors.New("job category filter version conflict")
	ErrIdempotencyConflict = errors.New("job category filter idempotency conflict")
	ErrInvalidInput        = errors.New("invalid job category filter")
	ErrInvalidCategory     = errors.New("invalid job category for this filter")
	ErrInvalidOption       = errors.New("invalid job category filter option")
	ErrOptionInUse         = errors.New("job category filter option is selected by a job")
)

type Translation struct {
	Locale string `json:"locale"`
	Title  string `json:"title"`
}

type Option struct {
	PublicID     string `json:"public_id"`
	LegacyID     *int64 `json:"legacy_id,omitempty"`
	DisplayOrder int    `json:"display_order"`
	Title        string `json:"title,omitempty"`
	// SelectionCount compte les offres vivantes qui cochent cette option :
	// c'est ce qui interdit de la retirer.
	SelectionCount int           `json:"selection_count"`
	Translations   []Translation `json:"translations,omitempty"`
}

type Filter struct {
	PublicID       string `json:"public_id"`
	LegacyID       *int64 `json:"legacy_id,omitempty"`
	CategoryID     string `json:"category_id"`
	CategoryTitle  string `json:"category_title,omitempty"`
	CategoryParent string `json:"category_parent_id,omitempty"`
	Title          string `json:"title,omitempty"`

	OptionCount    int `json:"option_count"`
	SelectionCount int `json:"selection_count"`

	Version   int64     `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	// Détail, renseigné par Find seulement.
	Translations []Translation `json:"translations,omitempty"`
	Options      []Option      `json:"options,omitempty"`
}

type Summary struct {
	Filters        int `json:"filters"`
	Options        int `json:"options"`
	Categories     int `json:"categories"`
	WithoutOption  int `json:"without_option"`
	SelectedByAJob int `json:"selected_by_a_job"`
}

// CategoryOption alimente la liste de choix du formulaire, et remplace la
// lecture `admin/jobs/filters/get-by-category-id/{id}` de la source, qui
// n'avait aucun contrôle d'autorisation.
type CategoryOption struct {
	PublicID    string  `json:"public_id"`
	ParentID    *string `json:"parent_id,omitempty"`
	Title       string  `json:"title"`
	FilterCount int     `json:"filter_count"`
}

type Query struct {
	Search, Locale, CategoryID string
	Page, PerPage              int
}

type PageMetadata struct {
	CurrentPage int `json:"current_page"`
	LastPage    int `json:"last_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
}

type Page struct {
	Items   []Filter     `json:"items"`
	Page    PageMetadata `json:"pagination"`
	Summary Summary      `json:"summary"`
}

// OptionInput décrit une option voulue. Un `public_id` vide signifie « à
// créer » ; l'ordre de la liste fait l'ordre d'affichage.
type OptionInput struct {
	PublicID string `json:"public_id,omitempty"`
	Title    string `json:"title"`
}

type Input struct {
	Locale     string
	CategoryID string
	Title      string
	Options    []OptionInput
}

type CreateCommand struct {
	ActorID, IdempotencyKey string
	Input                   Input
}

type UpdateCommand struct {
	ActorID, FilterID, IdempotencyKey string
	ExpectedVersion                   int64
	Input                             Input
}

type DeleteCommand struct {
	ActorID, FilterID, IdempotencyKey string
	ExpectedVersion                   int64
}

type MutationReceipt struct {
	Filter Filter `json:"filter"`
	Reused bool   `json:"reused,omitempty"`
}

type DeleteReceipt struct {
	FilterID string `json:"filter_id"`
	Reused   bool   `json:"reused,omitempty"`
}

type Repository interface {
	List(context.Context, Query) (Page, error)
	Find(context.Context, string, string) (Filter, error)
	Categories(context.Context, string) ([]CategoryOption, error)
	ByCategory(context.Context, string, string) ([]Filter, error)
	Create(context.Context, CreateCommand) (MutationReceipt, error)
	Update(context.Context, UpdateCommand) (MutationReceipt, error)
	Delete(context.Context, DeleteCommand) (DeleteReceipt, error)
}
