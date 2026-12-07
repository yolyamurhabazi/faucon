package accountadministration

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound            = errors.New("administrative account not found")
	ErrVersionConflict     = errors.New("administrative account version conflict")
	ErrIdempotencyConflict = errors.New("administrative account idempotency conflict")
	ErrSelfLockout         = errors.New("administrator cannot lock their own account")
	ErrLastAdministrator   = errors.New("last active administrator cannot be locked")
	ErrInvalidTransition   = errors.New("administrative account transition is invalid")
	ErrInvalidRoles        = errors.New("administrative account roles are invalid")
	ErrInvalidGroup        = errors.New("administrative account group is invalid")
	ErrContactConflict     = errors.New("administrative account contact already exists")
	ErrExportTooLarge      = errors.New("administrative account export is too large")
)

type Account struct {
	PublicID              string     `json:"public_id"`
	LegacyID              *int64     `json:"legacy_id,omitempty"`
	DisplayName           string     `json:"display_name"`
	Username              string     `json:"username,omitempty"`
	Email                 string     `json:"email,omitempty"`
	Mobile                string     `json:"mobile,omitempty"`
	AvatarPath            string     `json:"avatar_path,omitempty"`
	Headline              string     `json:"headline,omitempty"`
	Status                string     `json:"status"`
	Roles                 []string   `json:"roles"`
	RoleIDs               []string   `json:"role_ids"`
	PrimaryRoleID         string     `json:"primary_role_id"`
	ContactVerified       bool       `json:"contact_verified"`
	AccessContent         bool       `json:"access_content"`
	Banned                bool       `json:"banned"`
	BannedFrom            *time.Time `json:"banned_from,omitempty"`
	BannedUntil           *time.Time `json:"banned_until,omitempty"`
	LoginCount            int        `json:"login_count"`
	AdministrationVersion int64      `json:"version"`
	Locale                string     `json:"locale,omitempty"`
	Timezone              string     `json:"timezone,omitempty"`
	Currency              string     `json:"currency,omitempty"`
	GroupID               string     `json:"group_id,omitempty"`
	GroupName             string     `json:"group_name,omitempty"`
	ActiveSessions        int        `json:"active_sessions"`
	CreatedAt             time.Time  `json:"created_at"`
	UpdatedAt             time.Time  `json:"updated_at"`
	LastSeenAt            *time.Time `json:"last_seen_at,omitempty"`
}

type Query struct {
	Search       string
	Status       string
	Role         string
	Verification string
	Access       string
	Suspension   string
	Page         int
	PerPage      int
}

type PageMetadata struct {
	CurrentPage int `json:"current_page"`
	LastPage    int `json:"last_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
}

type Page struct {
	Items []Account
	Page  PageMetadata
}

type ExportAccount struct {
	PublicID        string
	LegacyID        *int64
	DisplayName     string
	Email           string
	Mobile          string
	Status          string
	Roles           []string
	GroupName       string
	ContactVerified bool
	AccessContent   bool
	Banned          bool
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type UpdateCommand struct {
	ActorID         string
	AccountID       string
	IdempotencyKey  string
	ExpectedVersion int64
	Status          string
	ContactVerified bool
	AccessContent   bool
	ChangeRoles     bool
	RoleIDs         []string
	PrimaryRoleID   string
}

type UpdateIdentityCommand struct {
	ActorID         string
	AccountID       string
	IdempotencyKey  string
	ExpectedVersion int64
	DisplayName     string
	Username        string
	Email           string
	Mobile          string
	Locale          string
	Timezone        string
	Currency        string
	GroupID         string
}

type UpdateSuspensionCommand struct {
	ActorID         string
	AccountID       string
	IdempotencyKey  string
	ExpectedVersion int64
	Banned          bool
	BannedFrom      *time.Time
	BannedUntil     *time.Time
}

type CreateCommand struct {
	ActorID             string
	IdempotencyKey      string
	DisplayName         string
	Username            string
	Email               string
	Mobile              string
	PasswordHash        string
	PasswordFingerprint string
	Status              string
	ContactVerified     bool
	AccessContent       bool
	RoleIDs             []string
	PrimaryRoleID       string
	GroupID             string
	Locale              string
	Timezone            string
}

type RoleOption struct {
	PublicID        string `json:"public_id"`
	Code            string `json:"code"`
	Caption         string `json:"caption"`
	IsSystem        bool   `json:"is_system"`
	IsAdministrator bool   `json:"is_administrator"`
}

type GroupOption struct {
	PublicID string `json:"public_id"`
	Name     string `json:"name"`
}

type MutationReceipt struct {
	Account Account `json:"account"`
	Reused  bool    `json:"reused,omitempty"`
}

type RevokeSessionsCommand struct {
	ActorID        string
	AccountID      string
	IdempotencyKey string
}

type RevokeSessionsReceipt struct {
	AccountID       string `json:"account_id"`
	RevokedSessions int64  `json:"revoked_sessions"`
	Reused          bool   `json:"reused,omitempty"`
}

type Repository interface {
	List(context.Context, Query) (Page, error)
	Export(context.Context, Query) ([]ExportAccount, error)
	Find(context.Context, string) (Account, error)
	FindLegacy(context.Context, int64) (Account, error)
	RoleOptions(context.Context, string) ([]RoleOption, error)
	GroupOptions(context.Context) ([]GroupOption, error)
	Create(context.Context, CreateCommand) (MutationReceipt, error)
	Update(context.Context, UpdateCommand) (MutationReceipt, error)
	UpdateIdentity(context.Context, UpdateIdentityCommand) (MutationReceipt, error)
	UpdateSuspension(context.Context, UpdateSuspensionCommand) (MutationReceipt, error)
	RevokeSessions(context.Context, RevokeSessionsCommand) (RevokeSessionsReceipt, error)
}
