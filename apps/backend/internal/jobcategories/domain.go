// Package jobcategories administre les catégories d'offres d'emploi.
//
// Tranche J1 d'admin/jobs, et la première du domaine. Une catégorie et ses
// sous-catégories s'éditent ensemble, comme dans la source : le formulaire
// pose l'état complet de la branche, et les sous-catégories absentes de
// l'envoi sont retirées.
//
// Deux défauts de la source sont corrigés ici. La suppression n'interrogeait
// aucune dépendance : supprimer une catégorie effaçait ses sous-catégories et
// laissait les offres qui s'y rattachaient sans catégorie. Et la position
// d'affichage était calculée par `count(*) + 1`, donc deux créations
// simultanées recevaient la même.
package jobcategories

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound            = errors.New("job category not found")
	ErrVersionConflict     = errors.New("job category version conflict")
	ErrIdempotencyConflict = errors.New("job category idempotency conflict")
	ErrInvalidInput        = errors.New("invalid job category")
	ErrCategoryInUse       = errors.New("job category is in use")
	ErrInvalidParent       = errors.New("invalid job category parent")
)

// Translation porte le contenu rédactionnel d'une catégorie pour une langue,
// y compris les deux champs SEO de bas de page que la cible n'avait pas.
type Translation struct {
	Locale               string `json:"locale"`
	Title                string `json:"title"`
	Subtitle             string `json:"subtitle,omitempty"`
	BottomSEOTitle       string `json:"bottom_seo_title,omitempty"`
	BottomSEODescription string `json:"bottom_seo_description,omitempty"`
}

// SubCategory est une catégorie de second niveau. L'arbre ne va pas plus
// loin : un déclencheur de la base le garantit.
type SubCategory struct {
	PublicID     string        `json:"public_id"`
	LegacyID     *int64        `json:"legacy_id,omitempty"`
	DisplayOrder int           `json:"display_order"`
	IconPath     string        `json:"icon_path,omitempty"`
	Active       bool          `json:"active"`
	Title        string        `json:"title,omitempty"`
	Subtitle     string        `json:"subtitle,omitempty"`
	JobCount     int           `json:"job_count"`
	Translations []Translation `json:"translations,omitempty"`
}

type Category struct {
	PublicID     string `json:"public_id"`
	LegacyID     *int64 `json:"legacy_id,omitempty"`
	DisplayOrder int    `json:"display_order"`
	IconPath     string `json:"icon_path,omitempty"`
	Active       bool   `json:"active"`

	Title                string `json:"title,omitempty"`
	Subtitle             string `json:"subtitle,omitempty"`
	BottomSEOTitle       string `json:"bottom_seo_title,omitempty"`
	BottomSEODescription string `json:"bottom_seo_description,omitempty"`

	// JobCount ne compte que les offres directement rattachées ; les offres
	// des sous-catégories sont comptées par celles-ci.
	JobCount         int `json:"job_count"`
	SubCategoryCount int `json:"sub_category_count"`
	// JobCountWithSubCategories est ce que l'écran affiche en tête de ligne.
	JobCountWithSubCategories int `json:"job_count_with_sub_categories"`

	Version   int64     `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	// Détail, renseigné par Find seulement.
	Translations  []Translation `json:"translations,omitempty"`
	SubCategories []SubCategory `json:"sub_categories,omitempty"`
}

// Summary donne les totaux du référentiel, pas de la page.
type Summary struct {
	Roots         int `json:"roots"`
	SubCategories int `json:"sub_categories"`
	Active        int `json:"active"`
	Inactive      int `json:"inactive"`
	Unused        int `json:"unused"`
}

type Query struct {
	Search, Locale string
	Page, PerPage  int
}

type PageMetadata struct {
	CurrentPage int `json:"current_page"`
	LastPage    int `json:"last_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
}

type Page struct {
	Items   []Category   `json:"items"`
	Page    PageMetadata `json:"pagination"`
	Summary Summary      `json:"summary"`
}

// Option alimente la liste de choix d'un formulaire d'offre, et remplace la
// recherche de la source, qui n'avait aucun contrôle de permission.
type Option struct {
	PublicID string  `json:"public_id"`
	ParentID *string `json:"parent_id,omitempty"`
	Title    string  `json:"title"`
	Active   bool    `json:"active"`
	JobCount int     `json:"job_count"`
}

// SubCategoryInput décrit une sous-catégorie voulue. Un `public_id` vide
// signifie « à créer » ; l'ordre de la liste fait l'ordre d'affichage.
type SubCategoryInput struct {
	PublicID             string `json:"public_id,omitempty"`
	IconPath             string `json:"icon_path"`
	Active               bool   `json:"active"`
	Title                string `json:"title"`
	Subtitle             string `json:"subtitle"`
	BottomSEOTitle       string `json:"bottom_seo_title,omitempty"`
	BottomSEODescription string `json:"bottom_seo_description,omitempty"`
}

type Input struct {
	Locale               string
	IconPath             string
	Active               bool
	Title                string
	Subtitle             string
	BottomSEOTitle       string
	BottomSEODescription string
	SubCategories        []SubCategoryInput
}

type CreateCommand struct {
	ActorID, IdempotencyKey string
	Input                   Input
}

type UpdateCommand struct {
	ActorID, CategoryID, IdempotencyKey string
	ExpectedVersion                     int64
	Input                               Input
}

type DeleteCommand struct {
	ActorID, CategoryID, IdempotencyKey string
	ExpectedVersion                     int64
}

type MutationReceipt struct {
	Category Category `json:"category"`
	Reused   bool     `json:"reused,omitempty"`
}

type DeleteReceipt struct {
	CategoryID string `json:"category_id"`
	Reused     bool   `json:"reused,omitempty"`
}

type Repository interface {
	List(context.Context, Query) (Page, error)
	Find(context.Context, string, string) (Category, error)
	Options(context.Context, string) ([]Option, error)
	Create(context.Context, CreateCommand) (MutationReceipt, error)
	Update(context.Context, UpdateCommand) (MutationReceipt, error)
	Delete(context.Context, DeleteCommand) (DeleteReceipt, error)
}
