package meetingbookings

import (
	"context"
	"errors"
)

var (
	ErrBookingNotFound     = errors.New("meeting booking not found")
	ErrAccessUnavailable   = errors.New("meeting booking access unavailable")
	ErrInvalidTransition   = errors.New("meeting booking transition is invalid")
	ErrIdempotencyConflict = errors.New("meeting booking idempotency conflict")
	ErrInstructorNotFound  = errors.New("meeting instructor not found")
	ErrMeetingUnavailable  = errors.New("meeting booking is unavailable")
	ErrMeetingOwner        = errors.New("meeting owner cannot book their own meeting")
	ErrMeetingBlocked      = errors.New("meeting participants are blocked")
	ErrSlotUnavailable     = errors.New("meeting slot is unavailable")
	ErrParticipantCount    = errors.New("meeting participant count is invalid")
)

const (
	ReservationsView = "reservations"
	RequestsView     = "requests"
)

type Query struct {
	AccountID   string
	View        string
	Search      string
	Status      string
	MeetingType string
	From        string
	To          string
	Page        int
	PerPage     int
}

type Counterpart struct {
	PublicID    string `json:"public_id"`
	Username    string `json:"username,omitempty"`
	DisplayName string `json:"display_name"`
	Avatar      string `json:"avatar,omitempty"`
	ProfileURL  string `json:"profile_url,omitempty"`
}

type Booking struct {
	PublicID         string       `json:"public_id"`
	Counterpart      Counterpart  `json:"counterpart"`
	BookingDate      string       `json:"booking_date"`
	StartsAt         string       `json:"starts_at"`
	EndsAt           string       `json:"ends_at"`
	TimeLabel        string       `json:"time_label"`
	MeetingType      string       `json:"meeting_type"`
	ParticipantCount int          `json:"participant_count"`
	Currency         string       `json:"currency"`
	PaidAmountMinor  int64        `json:"paid_amount_minor"`
	PaidAmountLabel  string       `json:"paid_amount_label"`
	DiscountPercent  *int         `json:"discount_percent,omitempty"`
	Description      string       `json:"description,omitempty"`
	Status           string       `json:"status"`
	Capabilities     Capabilities `json:"capabilities"`
	ReservedAt       string       `json:"reserved_at,omitempty"`
	CreatedAt        string       `json:"created_at"`
}

type Capabilities struct {
	AccessConfigured bool `json:"access_configured"`
	CanConfigure     bool `json:"can_configure_access"`
	CanJoin          bool `json:"can_join"`
	CanFinish        bool `json:"can_finish"`
}

type AccessDetails struct {
	BookingPublicID string `json:"booking_public_id"`
	Link            string `json:"link"`
	Password        string `json:"password,omitempty"`
	ConfiguredAt    string `json:"configured_at,omitempty"`
}

type ConfigureAccessCommand struct {
	ActorID        string
	BookingID      string
	IdempotencyKey string
	Link           string
	Password       string
}

type FinishCommand struct {
	ActorID        string
	BookingID      string
	View           string
	IdempotencyKey string
}

type MutationResult struct {
	BookingPublicID  string `json:"booking_public_id"`
	Status           string `json:"status"`
	AccessConfigured bool   `json:"access_configured"`
	Reused           bool   `json:"reused"`
}

type Summary struct {
	Total           int   `json:"total"`
	Pending         int   `json:"pending"`
	Open            int   `json:"open"`
	Finished        int   `json:"finished"`
	Canceled        int   `json:"canceled"`
	ActiveMinutes   int64 `json:"active_minutes"`
	PaidAmountMinor int64 `json:"paid_amount_minor"`
}

type Pagination struct {
	CurrentPage int `json:"current_page"`
	PerPage     int `json:"per_page"`
	Total       int `json:"total"`
	LastPage    int `json:"last_page"`
}

type Workspace struct {
	View       string     `json:"view"`
	Items      []Booking  `json:"items"`
	Summary    Summary    `json:"summary"`
	Pagination Pagination `json:"pagination"`
}

type PublicInstructor struct {
	PublicID   string `json:"public_id"`
	Username   string `json:"username"`
	Name       string `json:"name"`
	Headline   string `json:"headline,omitempty"`
	Bio        string `json:"bio,omitempty"`
	AvatarURL  string `json:"avatar_url,omitempty"`
	ProfileURL string `json:"profile_url"`
}

type PublicMeetingSettings struct {
	PublicID                 string `json:"public_id"`
	Currency                 string `json:"currency"`
	Timezone                 string `json:"timezone"`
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

type PublicSlot struct {
	PublicID           string   `json:"public_id"`
	MeetingType        string   `json:"meeting_type"`
	StartTime          string   `json:"start_time"`
	EndTime            string   `json:"end_time"`
	TimeLabel          string   `json:"time_label"`
	Description        string   `json:"description,omitempty"`
	DurationMinutes    int      `json:"duration_minutes"`
	OnlinePriceMinor   *int64   `json:"online_price_minor,omitempty"`
	InPersonPriceMinor *int64   `json:"in_person_price_minor,omitempty"`
	AvailableTypes     []string `json:"available_types"`
}

type PublicAvailability struct {
	Instructor   PublicInstructor      `json:"instructor"`
	Settings     PublicMeetingSettings `json:"settings"`
	SelectedDate string                `json:"selected_date"`
	MinimumDate  string                `json:"minimum_date"`
	MaximumDate  string                `json:"maximum_date"`
	DayLabel     string                `json:"day_label"`
	Slots        []PublicSlot          `json:"slots"`
	IsOwner      bool                  `json:"is_owner"`
}

type PublicAvailabilityQuery struct {
	Username string
	ViewerID string
	Date     string
}

type ReserveCommand struct {
	ActorID          string
	Username         string
	SlotID           string
	Date             string
	MeetingType      string
	ParticipantCount int
	Description      string
	IdempotencyKey   string
}

type ReserveResult struct {
	BookingPublicID  string `json:"booking_public_id"`
	CartItemPublicID string `json:"cart_item_public_id,omitempty"`
	Currency         string `json:"currency"`
	AmountMinor      int64  `json:"amount_minor"`
	Free             bool   `json:"free"`
	RedirectTo       string `json:"redirect_to"`
	Reused           bool   `json:"reused"`
}

type PublicRepository interface {
	Availability(context.Context, PublicAvailabilityQuery) (PublicAvailability, error)
	Reserve(context.Context, ReserveCommand) (ReserveResult, error)
}

type Repository interface {
	List(context.Context, Query) (Workspace, error)
	Access(context.Context, string, string, string) (AccessDetails, error)
	ConfigureAccess(context.Context, ConfigureAccessCommand) (MutationResult, error)
	Finish(context.Context, FinishCommand) (MutationResult, error)
}
