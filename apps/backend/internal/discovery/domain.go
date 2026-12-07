package discovery

import (
	"context"
	"errors"
	"time"
)

var ErrInvalidQuery = errors.New("invalid global search query")

const (
	defaultPerType = 5
	maximumPerType = 12
)

var supportedTypes = map[string]bool{
	"courses": true, "bundles": true, "research": true, "jobs": true, "profiles": true,
	"instructors": true, "organizations": true, "projects": true, "startups": true, "products": true, "blog": true,
	"forums": true,
	"events": true,
}

type Query struct {
	Search   string
	Type     string
	Locale   string
	ViewerID string
	PerType  int
}

type Result struct {
	PublicID     string    `json:"public_id"`
	Type         string    `json:"type"`
	Title        string    `json:"title"`
	Summary      string    `json:"summary,omitempty"`
	CanonicalURL string    `json:"canonical_url"`
	Image        string    `json:"image,omitempty"`
	Meta         string    `json:"meta,omitempty"`
	UpdatedAt    time.Time `json:"updated_at"`
	Score        int       `json:"score"`
}

type Group struct {
	Type  string   `json:"type"`
	Count int      `json:"count"`
	Items []Result `json:"items"`
}

type Page struct {
	Query  string  `json:"query"`
	Total  int     `json:"total"`
	Groups []Group `json:"groups"`
}

type Repository interface {
	Search(context.Context, Query) (Page, error)
}
