package notifications

import (
	"context"
	"errors"
	"time"
)

var ErrNotFound = errors.New("notification not found")

type Item struct {
	PublicID  string         `json:"public_id"`
	Category  string         `json:"category"`
	Title     string         `json:"title"`
	Body      string         `json:"body"`
	ActionURL string         `json:"action_url,omitempty"`
	Resource  Resource       `json:"resource"`
	Data      map[string]any `json:"data"`
	Read      bool           `json:"read"`
	CreatedAt time.Time      `json:"created_at"`
}

type Resource struct {
	Type     string `json:"type,omitempty"`
	PublicID string `json:"public_id,omitempty"`
}

type Query struct {
	AccountID string
	Locale    string
	Status    string
	Page      int
	PerPage   int
}

type PageMeta struct {
	CurrentPage int `json:"current_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
	LastPage    int `json:"last_page"`
}

type Page struct {
	Items      []Item   `json:"items"`
	Pagination PageMeta `json:"pagination"`
	Unread     int      `json:"unread"`
}

type Repository interface {
	List(context.Context, Query) (Page, error)
	UnreadCount(context.Context, string) (int, error)
	MarkRead(context.Context, string, string) (Item, error)
	MarkAllRead(context.Context, string) (int64, error)
	Dismiss(context.Context, string, string) error
}
