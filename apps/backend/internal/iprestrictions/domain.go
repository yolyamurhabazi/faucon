package iprestrictions

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound            = errors.New("ip restriction not found")
	ErrVersionConflict     = errors.New("ip restriction version conflict")
	ErrDuplicate           = errors.New("ip restriction already exists")
	ErrIdempotencyConflict = errors.New("ip restriction idempotency conflict")
)

type Rule struct {
	PublicID  string    `json:"public_id"`
	Type      string    `json:"type"`
	Value     string    `json:"value"`
	Reason    string    `json:"reason"`
	Active    bool      `json:"active"`
	Version   int64     `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Query struct {
	Search, Type, Status string
	Page, PerPage        int
}
type PageMetadata struct {
	CurrentPage int `json:"current_page"`
	LastPage    int `json:"last_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
}
type Page struct {
	Items []Rule
	Page  PageMetadata
}
type MutationReceipt struct {
	Rule   Rule `json:"rule"`
	Reused bool `json:"reused,omitempty"`
}
type DeleteReceipt struct {
	RuleID string `json:"rule_id"`
	Reused bool   `json:"reused,omitempty"`
}

type CreateCommand struct {
	ActorID, IdempotencyKey, Type, Value, Reason string
	Active                                       bool
}
type UpdateCommand struct {
	ActorID, RuleID, IdempotencyKey, Type, Value, Reason string
	Active                                               bool
	ExpectedVersion                                      int64
}
type DeleteCommand struct {
	ActorID, RuleID, IdempotencyKey string
	ExpectedVersion                 int64
}

type Repository interface {
	List(context.Context, Query) (Page, error)
	Active(context.Context) ([]Rule, error)
	Create(context.Context, CreateCommand) (MutationReceipt, error)
	Update(context.Context, UpdateCommand) (MutationReceipt, error)
	Delete(context.Context, DeleteCommand) (DeleteReceipt, error)
}
