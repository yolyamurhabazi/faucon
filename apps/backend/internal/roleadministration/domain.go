package roleadministration

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound            = errors.New("administrative role not found")
	ErrVersionConflict     = errors.New("administrative role version conflict")
	ErrIdempotencyConflict = errors.New("administrative role idempotency conflict")
	ErrDuplicateCode       = errors.New("administrative role code already exists")
	ErrProtectedRole       = errors.New("administrative role is protected")
	ErrRoleInUse           = errors.New("administrative role is assigned to accounts")
	ErrInvalidPermissions  = errors.New("administrative role contains invalid permissions")
)

type Role struct {
	PublicID        string    `json:"public_id"`
	Code            string    `json:"code"`
	Caption         string    `json:"caption"`
	IsAdministrator bool      `json:"is_administrator"`
	IsSystem        bool      `json:"is_system"`
	Version         int64     `json:"version"`
	AccountCount    int       `json:"account_count"`
	PermissionCount int       `json:"permission_count"`
	PermissionIDs   []string  `json:"permission_ids"`
	PermissionCodes []string  `json:"permission_codes"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type Permission struct {
	PublicID string `json:"public_id"`
	ParentID string `json:"parent_id,omitempty"`
	Code     string `json:"code"`
	Caption  string `json:"caption"`
	Audience string `json:"audience"`
}

type Query struct {
	Search  string
	Locale  string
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
	Items []Role
	Page  PageMetadata
}

type CreateCommand struct {
	ActorID         string
	IdempotencyKey  string
	Code            string
	Caption         string
	Locale          string
	IsAdministrator bool
	PermissionIDs   []string
}

type UpdateCommand struct {
	ActorID         string
	RoleID          string
	IdempotencyKey  string
	ExpectedVersion int64
	Caption         string
	Locale          string
	IsAdministrator bool
	PermissionIDs   []string
}

type DeleteCommand struct {
	ActorID         string
	RoleID          string
	IdempotencyKey  string
	ExpectedVersion int64
}

type MutationReceipt struct {
	Role   Role `json:"role"`
	Reused bool `json:"reused,omitempty"`
}

type DeleteReceipt struct {
	RoleID string `json:"role_id"`
	Code   string `json:"code"`
	Reused bool   `json:"reused,omitempty"`
}

type Repository interface {
	List(context.Context, Query) (Page, error)
	Find(context.Context, string, string) (Role, error)
	Permissions(context.Context, string) ([]Permission, error)
	Create(context.Context, CreateCommand) (MutationReceipt, error)
	Update(context.Context, UpdateCommand) (MutationReceipt, error)
	Delete(context.Context, DeleteCommand) (DeleteReceipt, error)
}
