package community

import (
	"context"
	"errors"
	"time"
)

var ErrNotFound = errors.New("blog post not found")

const (
	defaultPageSize = 9
	maximumPageSize = 48
)

type Query struct {
	Search   string
	Category string
	Author   string
	Sort     string
	Locale   string
	ViewerID string
	Page     int
	PerPage  int
}

type PageMeta struct {
	CurrentPage int `json:"current_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
	LastPage    int `json:"last_page"`
}

type Author struct {
	PublicID    string `json:"public_id"`
	Username    string `json:"username,omitempty"`
	DisplayName string `json:"display_name"`
	Avatar      string `json:"avatar,omitempty"`
	Headline    string `json:"headline,omitempty"`
}

type Category struct {
	PublicID  string `json:"public_id"`
	Slug      string `json:"slug"`
	Title     string `json:"title"`
	Subtitle  string `json:"subtitle,omitempty"`
	Cover     string `json:"cover,omitempty"`
	Thumbnail string `json:"thumbnail,omitempty"`
	Featured  bool   `json:"featured"`
	Posts     int    `json:"posts"`
}

type Metrics struct {
	Views       int64 `json:"views"`
	Comments    int   `json:"comments"`
	ReadingTime int   `json:"reading_time_minutes"`
}

type Post struct {
	PublicID        string    `json:"public_id"`
	Slug            string    `json:"slug"`
	Title           string    `json:"title"`
	Subtitle        string    `json:"subtitle,omitempty"`
	Description     string    `json:"description,omitempty"`
	MetaDescription string    `json:"meta_description,omitempty"`
	Content         string    `json:"content,omitempty"`
	Image           string    `json:"image,omitempty"`
	CommentsEnabled bool      `json:"comments_enabled"`
	Author          Author    `json:"author"`
	Category        *Category `json:"category,omitempty"`
	Metrics         Metrics   `json:"metrics"`
	Related         []Post    `json:"related"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
	CanonicalPath   string    `json:"canonical_path"`
	internalID      string
}

type Page struct {
	Items []Post
	Page  PageMeta
}

type Repository interface {
	List(context.Context, Query) (Page, error)
	Find(context.Context, string, string, string) (Post, error)
	Categories(context.Context, string, string) ([]Category, error)
}
