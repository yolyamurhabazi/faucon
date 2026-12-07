package projectworkspace

import (
	"context"
	"errors"
)

var ErrIdempotencyConflict = errors.New("project idempotency conflict")

type Project struct {
	PublicID                string `json:"public_id"`
	Slug                    string `json:"slug"`
	Title                   string `json:"title"`
	Summary                 string `json:"summary,omitempty"`
	Description             string `json:"description,omitempty"`
	CoverImage              string `json:"cover_image,omitempty"`
	DemoURL                 string `json:"demo_url,omitempty"`
	RepositoryURL           string `json:"repository_url,omitempty"`
	Visibility              string `json:"visibility"`
	Status                  string `json:"status"`
	LookingForCollaborators bool   `json:"looking_for_collaborators"`
	PublicURL               string `json:"public_url"`
	CreatedAt               string `json:"created_at"`
	UpdatedAt               string `json:"updated_at"`
}

type PageMeta struct {
	CurrentPage int `json:"current_page"`
	LastPage    int `json:"last_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
}

type Page struct {
	Projects []Project `json:"projects"`
	Page     PageMeta  `json:"pagination"`
}

type CreateCommand struct {
	OwnerID                 string
	IdempotencyKey          string
	Title                   string
	Summary                 string
	Description             string
	CoverImage              string
	DemoURL                 string
	RepositoryURL           string
	Visibility              string
	LookingForCollaborators bool
}

type CreateResult struct {
	Project Project `json:"project"`
	Reused  bool    `json:"reused"`
}

type Repository interface {
	ListOwned(context.Context, string, int, int) (Page, error)
	Create(context.Context, CreateCommand) (CreateResult, error)
}
