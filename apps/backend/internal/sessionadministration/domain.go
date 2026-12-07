package sessionadministration

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound            = errors.New("administrative session not found")
	ErrInvalidTransition   = errors.New("administrative session transition is invalid")
	ErrIdempotencyConflict = errors.New("administrative session idempotency conflict")
	ErrSelfLockout         = errors.New("administrator cannot revoke their own session")
)

type Record struct {
	PublicID        string     `json:"public_id"`
	Source          string     `json:"source"`
	AccountID       string     `json:"account_id"`
	DisplayName     string     `json:"display_name"`
	Email           string     `json:"email,omitempty"`
	Status          string     `json:"status"`
	Browser         string     `json:"browser,omitempty"`
	Device          string     `json:"device,omitempty"`
	OperatingSystem string     `json:"operating_system,omitempty"`
	Location        string     `json:"location,omitempty"`
	StartedAt       time.Time  `json:"started_at"`
	LastSeenAt      *time.Time `json:"last_seen_at,omitempty"`
	EndedAt         *time.Time `json:"ended_at,omitempty"`
	ExpiresAt       *time.Time `json:"expires_at,omitempty"`
	EndReason       string     `json:"end_reason,omitempty"`
	CanRevoke       bool       `json:"can_revoke"`
}

type Query struct {
	ActorID string
	Search  string
	Source  string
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
	Items []Record
	Page  PageMetadata
}

type RevokeCommand struct {
	ActorID        string
	SessionID      string
	IdempotencyKey string
}

type RevokeReceipt struct {
	SessionID string `json:"session_id"`
	AccountID string `json:"account_id"`
	Status    string `json:"status"`
	Reused    bool   `json:"reused,omitempty"`
}

type Repository interface {
	List(context.Context, Query) (Page, error)
	Revoke(context.Context, RevokeCommand) (RevokeReceipt, error)
}
