package accountdeletion

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound            = errors.New("account deletion request not found")
	ErrVersionConflict     = errors.New("account deletion request version conflict")
	ErrInvalidTransition   = errors.New("account deletion request transition invalid")
	ErrIdempotencyConflict = errors.New("account deletion request idempotency conflict")
	ErrSelfApproval        = errors.New("administrator cannot approve own deletion")
	ErrLastAdministrator   = errors.New("last active administrator cannot be deleted")
)

type Request struct {
	PublicID       string     `json:"public_id"`
	AccountID      string     `json:"account_id"`
	DisplayName    string     `json:"display_name"`
	Email          string     `json:"email,omitempty"`
	Status         string     `json:"status"`
	Version        int64      `json:"version"`
	RequestedAt    time.Time  `json:"requested_at"`
	ReviewedBy     string     `json:"reviewed_by,omitempty"`
	ReviewerName   string     `json:"reviewer_name,omitempty"`
	ReviewedAt     *time.Time `json:"reviewed_at,omitempty"`
	DecisionReason string     `json:"decision_reason,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

type Query struct {
	Search  string
	Status  string
	From    *time.Time
	To      *time.Time
	Page    int
	PerPage int
}

type PageMetadata struct {
	CurrentPage int `json:"current_page"`
	LastPage    int `json:"last_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
}

type Page struct {
	Items []Request
	Page  PageMetadata
}

type MutationReceipt struct {
	Request         Request `json:"request"`
	Reused          bool    `json:"reused,omitempty"`
	RevokedSessions int64   `json:"revoked_sessions,omitempty"`
}

type SubmitCommand struct {
	AccountID      string
	IdempotencyKey string
}

type CancelCommand struct {
	AccountID       string
	RequestID       string
	IdempotencyKey  string
	ExpectedVersion int64
}

type DecideCommand struct {
	ActorID         string
	RequestID       string
	IdempotencyKey  string
	Decision        string
	Reason          string
	ExpectedVersion int64
}

type Repository interface {
	FindByAccount(context.Context, string) (*Request, error)
	List(context.Context, Query) (Page, error)
	Submit(context.Context, SubmitCommand) (MutationReceipt, error)
	Cancel(context.Context, CancelCommand) (MutationReceipt, error)
	Decide(context.Context, DecideCommand) (MutationReceipt, error)
}
