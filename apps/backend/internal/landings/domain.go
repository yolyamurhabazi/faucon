package landings

import (
	"context"
	"errors"
	"time"
)

var ErrNotFound = errors.New("landing not found")

type Person struct {
	PublicID    string `json:"public_id"`
	DisplayName string `json:"display_name"`
	Username    string `json:"username,omitempty"`
	Avatar      string `json:"avatar,omitempty"`
	Headline    string `json:"headline,omitempty"`
}

type Component struct {
	PublicID     string         `json:"public_id"`
	Key          string         `json:"key"`
	Category     string         `json:"category"`
	Position     int            `json:"position"`
	Content      map[string]any `json:"content"`
	People       []Person       `json:"people,omitempty"`
	PreviewImage string         `json:"preview_image,omitempty"`
}

type Landing struct {
	PublicID      string      `json:"public_id"`
	Slug          string      `json:"slug"`
	Title         string      `json:"title"`
	PreviewImage  string      `json:"preview_image,omitempty"`
	Components    []Component `json:"components"`
	CreatedAt     time.Time   `json:"created_at"`
	UpdatedAt     time.Time   `json:"updated_at"`
	CanonicalPath string      `json:"canonical_path"`
}

type Repository interface {
	Find(context.Context, string, string) (Landing, error)
}
