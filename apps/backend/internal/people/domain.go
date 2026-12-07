package people

import (
	"context"
	"errors"
)

var ErrNotFound = errors.New("public person not found")

const (
	defaultPageSize = 12
	maximumPageSize = 48
)

type Query struct {
	Role        string
	Search      string
	Category    string
	Country     string
	Province    string
	City        string
	District    string
	MeetingType string
	Population  string
	Day         string
	MinTime     string
	MaxTime     string
	Verified    bool
	WithCourses bool
	Sort        string
	Locale      string
	ViewerID    string
	Page        int
	PerPage     int
}

type PageMeta struct {
	CurrentPage int `json:"current_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
	LastPage    int `json:"last_page"`
}

type Metrics struct {
	Courses     int `json:"courses"`
	Students    int `json:"students"`
	Instructors int `json:"instructors"`
	Products    int `json:"products"`
}

type Course struct {
	PublicID string `json:"public_id"`
	Slug     string `json:"slug"`
	Title    string `json:"title"`
	Summary  string `json:"summary,omitempty"`
	Image    string `json:"image,omitempty"`
}

type Person struct {
	PublicID        string   `json:"public_id"`
	Username        string   `json:"username"`
	URL             string   `json:"url"`
	DisplayName     string   `json:"display_name"`
	Role            string   `json:"role"`
	Bio             string   `json:"bio,omitempty"`
	Headline        string   `json:"headline,omitempty"`
	About           string   `json:"about,omitempty"`
	Avatar          string   `json:"avatar,omitempty"`
	Cover           string   `json:"cover,omitempty"`
	ContactVerified bool     `json:"contact_verified"`
	Metrics         Metrics  `json:"metrics"`
	Courses         []Course `json:"courses"`
	CreatedAt       string   `json:"created_at"`
	UpdatedAt       string   `json:"updated_at"`
	internalID      string
}

type Page struct {
	Items []Person
	Page  PageMeta
}

type Repository interface {
	List(context.Context, Query) (Page, error)
	Find(context.Context, string, string, string) (Person, error)
}
