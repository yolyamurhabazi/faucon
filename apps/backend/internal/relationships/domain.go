package relationships

import (
	"context"
	"errors"
)

var (
	ErrNotFound            = errors.New("relationship resource not found")
	ErrBlocked             = errors.New("relationship blocked")
	ErrSelf                = errors.New("self relationship forbidden")
	ErrIdempotencyConflict = errors.New("relationship idempotency conflict")
)

type Person struct {
	PublicID          string `json:"public_id"`
	Username          string `json:"username,omitempty"`
	DisplayName       string `json:"display_name"`
	Avatar            string `json:"avatar,omitempty"`
	ProfileSlug       string `json:"profile_slug,omitempty"`
	ProfessionalTitle string `json:"professional_title,omitempty"`
	ContactVerified   bool   `json:"contact_verified"`
}

type Relationship struct {
	PublicID  string `json:"public_id"`
	Status    string `json:"status"`
	Person    Person `json:"person"`
	CreatedAt string `json:"created_at"`
}

type Counts struct {
	Connections int `json:"connections"`
	Incoming    int `json:"incoming"`
	Outgoing    int `json:"outgoing"`
	Following   int `json:"following"`
	Blocked     int `json:"blocked"`
}

type Workspace struct {
	Incoming    []Relationship `json:"incoming"`
	Outgoing    []Relationship `json:"outgoing"`
	Connections []Relationship `json:"connections"`
	Following   []Relationship `json:"following"`
	Blocked     []Relationship `json:"blocked"`
	Suggestions []Person       `json:"suggestions"`
	Counts      Counts         `json:"counts"`
}

type Action struct {
	PublicID string `json:"public_id,omitempty"`
	Status   string `json:"status,omitempty"`
	Active   bool   `json:"active"`
	Created  bool   `json:"created,omitempty"`
	Reused   bool   `json:"reused"`
}

type Repository interface {
	Load(context.Context, string) (Workspace, error)
	Request(context.Context, string, string, string) (Action, error)
	Respond(context.Context, string, string, string, string) (Action, error)
	Disconnect(context.Context, string, string, string) (Action, error)
	ToggleFollow(context.Context, string, string, string) (Action, error)
	Block(context.Context, string, string, string, string) (Action, error)
	Unblock(context.Context, string, string, string) (Action, error)
}
