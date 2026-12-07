// Package jobreferentials administre les deux référentiels jumeaux des offres
// d'emploi : les types de contrat et les niveaux d'expérience.
//
// Tranches J2 et J3 d'admin/jobs. La source en faisait deux contrôleurs de six
// actions au comportement identique — même écran, même formulaire, même
// validation — séparés par deux permissions distinctes,
// `admin_jobs_employment_types` et `admin_jobs_experience_levels`. La cible
// garde les deux permissions séparées et n'écrit la logique qu'une fois : le
// référentiel est un paramètre, pas une copie.
//
// Trois défauts de la source sont corrigés ici.
//
// La suppression n'interrogeait rien. La clé étrangère des offres est
// `ON DELETE SET NULL` : supprimer un type de contrat vidait silencieusement
// le champ de chaque offre qui le portait. La cible refuse en 409.
//
// Deux entrées pouvaient porter le même titre dans la même langue, ce qui rend
// le choix d'une offre ambigu. L'unicité est désormais garantie par la base,
// insensible à la casse.
//
// L'icône était validée comme obligatoire par le formulaire mais restait
// facultative en base : une entrée sans icône était donc possible, et la
// vitrine l'affichait vide.
package jobreferentials

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound            = errors.New("job referential entry not found")
	ErrVersionConflict     = errors.New("job referential version conflict")
	ErrIdempotencyConflict = errors.New("job referential idempotency conflict")
	ErrInvalidInput        = errors.New("invalid job referential entry")
	ErrDuplicateTitle      = errors.New("job referential title already used in this locale")
	ErrEntryInUse          = errors.New("job referential entry is in use")
	ErrUnknownKind         = errors.New("unknown job referential")
)

// Kind décrit un référentiel. Les deux seuls existants sont déclarés dans
// `kinds`, et rien d'autre ne peut en atteindre les tables.
type Kind struct {
	Slug         string
	Permission   string
	Label        string
	table        string
	translations string
	foreignKey   string
	jobColumn    string
	titleUnique  string
	resource     string
	scope        string
	event        string
}

var kinds = map[string]Kind{
	"employment-types": {
		Slug:         "employment-types",
		Permission:   "admin_jobs_employment_types",
		Label:        "type de contrat",
		table:        "professional.job_employment_types",
		translations: "professional.job_employment_type_translations",
		foreignKey:   "employment_type_id",
		jobColumn:    "employment_type_id",
		titleUnique:  "professional_job_employment_type_title_unique",
		resource:     "job_employment_type",
		scope:        "professional.job_employment_type",
		event:        "JobEmploymentType",
	},
	"experience-levels": {
		Slug:         "experience-levels",
		Permission:   "admin_jobs_experience_levels",
		Label:        "niveau d'expérience",
		table:        "professional.job_experience_levels",
		translations: "professional.job_experience_level_translations",
		foreignKey:   "experience_level_id",
		jobColumn:    "experience_level_id",
		titleUnique:  "professional_job_experience_level_title_unique",
		resource:     "job_experience_level",
		scope:        "professional.job_experience_level",
		event:        "JobExperienceLevel",
	},
}

// KindBySlug ne rend que les deux référentiels déclarés.
func KindBySlug(slug string) (Kind, error) {
	kind, exists := kinds[slug]
	if !exists {
		return Kind{}, ErrUnknownKind
	}
	return kind, nil
}

// Kinds rend les référentiels dans un ordre stable, pour l'enregistrement des
// routes et pour les tests.
func Kinds() []Kind {
	return []Kind{kinds["employment-types"], kinds["experience-levels"]}
}

type Translation struct {
	Locale string `json:"locale"`
	Title  string `json:"title"`
}

type Entry struct {
	PublicID string `json:"public_id"`
	LegacyID *int64 `json:"legacy_id,omitempty"`
	IconPath string `json:"icon_path"`
	Active   bool   `json:"active"`
	Title    string `json:"title,omitempty"`
	// JobCount ne compte que les offres vivantes qui portent cette entrée.
	JobCount  int       `json:"job_count"`
	Version   int64     `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	// Translations n'est renseigné que par Find : l'écran d'édition a besoin
	// de toutes les langues, la liste d'une seule.
	Translations []Translation `json:"translations,omitempty"`
}

// Summary porte les totaux du référentiel entier, pas de la page affichée.
type Summary struct {
	Total    int `json:"total"`
	Active   int `json:"active"`
	Inactive int `json:"inactive"`
	Unused   int `json:"unused"`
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
	Items   []Entry      `json:"items"`
	Page    PageMetadata `json:"pagination"`
	Summary Summary      `json:"summary"`
}

type Input struct {
	Locale   string
	IconPath string
	Active   bool
	Title    string
}

type CreateCommand struct {
	ActorID, IdempotencyKey string
	Input                   Input
}

type UpdateCommand struct {
	ActorID, EntryID, IdempotencyKey string
	ExpectedVersion                  int64
	Input                            Input
}

type DeleteCommand struct {
	ActorID, EntryID, IdempotencyKey string
	ExpectedVersion                  int64
}

type MutationReceipt struct {
	Entry  Entry `json:"entry"`
	Reused bool  `json:"reused,omitempty"`
}

type DeleteReceipt struct {
	EntryID string `json:"entry_id"`
	Reused  bool   `json:"reused,omitempty"`
}

type Repository interface {
	List(context.Context, Kind, Query) (Page, error)
	Find(context.Context, Kind, string, string) (Entry, error)
	Create(context.Context, Kind, CreateCommand) (MutationReceipt, error)
	Update(context.Context, Kind, UpdateCommand) (MutationReceipt, error)
	Delete(context.Context, Kind, DeleteCommand) (DeleteReceipt, error)
}
