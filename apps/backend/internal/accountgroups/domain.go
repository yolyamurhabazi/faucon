package accountgroups

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound            = errors.New("account group not found")
	ErrVersionConflict     = errors.New("account group version conflict")
	ErrIdempotencyConflict = errors.New("account group idempotency conflict")
	ErrInvalidMembers      = errors.New("account group members are invalid")
)

type Member struct {
	PublicID    string `json:"public_id"`
	DisplayName string `json:"display_name"`
	Email       string `json:"email,omitempty"`
}

type Commission struct {
	Source string `json:"source"`
	Type   string `json:"type"`
	Value  string `json:"value"`
}

type Quotas struct {
	InstructorsCount     *int   `json:"instructors_count"`
	StudentsCount        *int   `json:"students_count"`
	CoursesCapacity      *int   `json:"courses_capacity"`
	CoursesCount         *int   `json:"courses_count"`
	MeetingCount         *int   `json:"meeting_count"`
	ProductCount         *int   `json:"product_count"`
	EventsCount          *int   `json:"events_count"`
	MeetingPackagesCount *int   `json:"meeting_packages_count"`
	JobsCount            *int   `json:"jobs_count"`
	Status               string `json:"status"`
}

type Group struct {
	PublicID        string       `json:"public_id"`
	Name            string       `json:"name"`
	Status          string       `json:"status"`
	DiscountPercent *float64     `json:"discount_percent"`
	Version         int64        `json:"version"`
	MemberCount     int          `json:"member_count"`
	Members         []Member     `json:"members"`
	Commissions     []Commission `json:"commissions"`
	Quotas          Quotas       `json:"quotas"`
	CreatedAt       time.Time    `json:"created_at"`
	UpdatedAt       time.Time    `json:"updated_at"`
}

type Query struct {
	Search  string
	Status  string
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
	Items []Group
	Page  PageMetadata
}

type CreateCommand struct {
	ActorID         string
	IdempotencyKey  string
	Name            string
	Status          string
	DiscountPercent *float64
	MemberIDs       []string
	Commissions     []Commission
}

type UpdateCommand struct {
	ActorID         string
	GroupID         string
	IdempotencyKey  string
	ExpectedVersion int64
	Name            string
	Status          string
	DiscountPercent *float64
	MemberIDs       []string
	Commissions     []Commission
}

type QuotaCommand struct {
	ActorID         string
	GroupID         string
	IdempotencyKey  string
	ExpectedVersion int64
	Quotas          Quotas
}

type DeleteCommand struct {
	ActorID         string
	GroupID         string
	IdempotencyKey  string
	ExpectedVersion int64
}

type MutationReceipt struct {
	Group  Group `json:"group"`
	Reused bool  `json:"reused,omitempty"`
}

type DeleteReceipt struct {
	GroupID string `json:"group_id"`
	Reused  bool   `json:"reused,omitempty"`
}

type Repository interface {
	List(context.Context, Query) (Page, error)
	Find(context.Context, string) (Group, error)
	MemberOptions(context.Context, string, int) ([]Member, error)
	Create(context.Context, CreateCommand) (MutationReceipt, error)
	Update(context.Context, UpdateCommand) (MutationReceipt, error)
	UpdateQuotas(context.Context, QuotaCommand) (MutationReceipt, error)
	Delete(context.Context, DeleteCommand) (DeleteReceipt, error)
}
