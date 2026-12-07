package badgeadministration

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound            = errors.New("badge definition not found")
	ErrVersionConflict     = errors.New("badge definition version conflict")
	ErrIdempotencyConflict = errors.New("badge definition idempotency conflict")
	ErrDuplicateThreshold  = errors.New("badge threshold already exists")
	ErrBadgeInUse          = errors.New("badge definition is already awarded")
	ErrAccountNotFound     = errors.New("badge account not found")
	ErrAwardNotFound       = errors.New("badge award not found")
	ErrAlreadyAwarded      = errors.New("badge already awarded to account")
)

var Types = []string{
	"register_date", "course_count", "course_rate", "sale_count", "support_rate",
	"product_sale_count", "make_topic", "send_post_in_topic", "instructor_blog", "jobs_count",
}

type Badge struct {
	PublicID       string    `json:"public_id"`
	Type           string    `json:"type"`
	Title          string    `json:"title"`
	Description    string    `json:"description"`
	ImagePath      string    `json:"image"`
	ConditionFrom  int64     `json:"condition_from"`
	ConditionTo    int64     `json:"condition_to"`
	RewardScore    *int      `json:"reward_score"`
	Version        int64     `json:"version"`
	AwardCount     int       `json:"award_count"`
	TranslationFor string    `json:"translation_locale"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type Query struct {
	Search  string
	Type    string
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
	Items []Badge
	Page  PageMetadata
}

type CreateCommand struct {
	ActorID        string
	IdempotencyKey string
	Type           string
	Title          string
	Description    string
	ImagePath      string
	Locale         string
	ConditionFrom  int64
	ConditionTo    int64
	RewardScore    *int
}

type UpdateCommand struct {
	ActorID         string
	BadgeID         string
	IdempotencyKey  string
	ExpectedVersion int64
	Title           string
	Description     string
	ImagePath       string
	Locale          string
	ConditionFrom   int64
	ConditionTo     int64
	RewardScore     *int
}

type DeleteCommand struct {
	ActorID         string
	BadgeID         string
	IdempotencyKey  string
	ExpectedVersion int64
}

type MutationReceipt struct {
	Badge  Badge `json:"badge"`
	Reused bool  `json:"reused,omitempty"`
}

type DeleteReceipt struct {
	BadgeID string `json:"badge_id"`
	Type    string `json:"type"`
	Reused  bool   `json:"reused,omitempty"`
}

type Award struct {
	PublicID  string    `json:"public_id"`
	AccountID string    `json:"account_id"`
	Badge     Badge     `json:"badge"`
	Source    string    `json:"source"`
	AwardedAt time.Time `json:"awarded_at"`
}

type AccountBadges struct {
	Awards    []Award `json:"awards"`
	Available []Badge `json:"available"`
}

type AwardCommand struct {
	ActorID        string
	AccountID      string
	BadgeID        string
	IdempotencyKey string
}

type RevokeAwardCommand struct {
	ActorID        string
	AccountID      string
	AwardID        string
	IdempotencyKey string
}

type AwardReceipt struct {
	Award  Award `json:"award"`
	Reused bool  `json:"reused,omitempty"`
}

type RevokeAwardReceipt struct {
	AwardID   string `json:"award_id"`
	AccountID string `json:"account_id"`
	Reused    bool   `json:"reused,omitempty"`
}

type Repository interface {
	List(context.Context, Query) (Page, error)
	Find(context.Context, string, string) (Badge, error)
	Create(context.Context, CreateCommand) (MutationReceipt, error)
	Update(context.Context, UpdateCommand) (MutationReceipt, error)
	Delete(context.Context, DeleteCommand) (DeleteReceipt, error)
	ListAccountBadges(context.Context, string, string) (AccountBadges, error)
	Award(context.Context, AwardCommand) (AwardReceipt, error)
	RevokeAward(context.Context, RevokeAwardCommand) (RevokeAwardReceipt, error)
}
