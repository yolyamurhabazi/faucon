package meetingsettings

import (
	"context"
	"errors"
)

var (
	ErrIdempotencyConflict = errors.New("meeting settings idempotency conflict")
	ErrNotConfigured       = errors.New("meeting settings are not configured")
	ErrSlotNotFound        = errors.New("meeting slot not found")
	ErrSlotConflict        = errors.New("meeting slot conflicts with an existing slot")
	ErrSlotBooked          = errors.New("meeting slot is referenced by a booking")
)

type Slot struct {
	PublicID    string `json:"public_id"`
	Day         string `json:"day"`
	MeetingType string `json:"meeting_type"`
	StartTime   string `json:"start_time"`
	EndTime     string `json:"end_time"`
	TimeLabel   string `json:"time_label"`
	Description string `json:"description,omitempty"`
	CreatedAt   string `json:"created_at"`
}

type Settings struct {
	PublicID                 string `json:"public_id,omitempty"`
	Configured               bool   `json:"configured"`
	Enabled                  bool   `json:"enabled"`
	Currency                 string `json:"currency"`
	OnlineAmountMinor        int64  `json:"online_amount_minor"`
	DiscountPercent          *int   `json:"discount_percent,omitempty"`
	InPerson                 bool   `json:"in_person"`
	InPersonAmountMinor      *int64 `json:"in_person_amount_minor,omitempty"`
	GroupMeeting             bool   `json:"group_meeting"`
	OnlineGroupMinStudents   *int   `json:"online_group_min_students,omitempty"`
	OnlineGroupMaxStudents   *int   `json:"online_group_max_students,omitempty"`
	OnlineGroupAmountMinor   *int64 `json:"online_group_amount_minor,omitempty"`
	InPersonGroupMinStudents *int   `json:"in_person_group_min_students,omitempty"`
	InPersonGroupMaxStudents *int   `json:"in_person_group_max_students,omitempty"`
	InPersonGroupAmountMinor *int64 `json:"in_person_group_amount_minor,omitempty"`
	PackagesEnabled          bool   `json:"packages_enabled"`
}

type Summary struct {
	SlotCount     int `json:"slot_count"`
	WeeklyMinutes int `json:"weekly_minutes"`
	OnlineSlots   int `json:"online_slots"`
	InPersonSlots int `json:"in_person_slots"`
}

type Workspace struct {
	Settings Settings `json:"settings"`
	Slots    []Slot   `json:"slots"`
	Summary  Summary  `json:"summary"`
}

type UpdateSettingsCommand struct {
	ActorID                  string
	IdempotencyKey           string
	Enabled                  bool
	Currency                 string
	OnlineAmountMinor        int64
	DiscountPercent          *int
	InPerson                 bool
	InPersonAmountMinor      *int64
	GroupMeeting             bool
	OnlineGroupMinStudents   *int
	OnlineGroupMaxStudents   *int
	OnlineGroupAmountMinor   *int64
	InPersonGroupMinStudents *int
	InPersonGroupMaxStudents *int
	InPersonGroupAmountMinor *int64
	PackagesEnabled          bool
}

type CreateSlotCommand struct {
	ActorID        string
	IdempotencyKey string
	Day            string
	MeetingType    string
	StartTime      string
	EndTime        string
	Description    string
}

type DeleteSlotCommand struct {
	ActorID        string
	IdempotencyKey string
	SlotID         string
}

type MutationResult struct {
	Workspace Workspace `json:"workspace"`
	Reused    bool      `json:"reused"`
}

type Repository interface {
	Get(context.Context, string) (Workspace, error)
	Update(context.Context, UpdateSettingsCommand) (MutationResult, error)
	CreateSlot(context.Context, CreateSlotCommand) (MutationResult, error)
	DeleteSlot(context.Context, DeleteSlotCommand) (MutationResult, error)
}
