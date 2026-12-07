package contact

import (
	"context"
	"errors"
	"time"
)

var (
	ErrIdempotencyConflict = errors.New("contact idempotency conflict")
	ErrRateLimited         = errors.New("contact rate limited")
	ErrNotFound            = errors.New("contact message not found")
	ErrInvalidState        = errors.New("contact message state transition is invalid")
)

type Settings struct {
	PhoneNumbers    []string `json:"phone_numbers"`
	EmailAddresses  []string `json:"email_addresses"`
	Address         string   `json:"address,omitempty"`
	Latitude        *float64 `json:"latitude,omitempty"`
	Longitude       *float64 `json:"longitude,omitempty"`
	MapZoom         int      `json:"map_zoom"`
	AdditionalTitle string   `json:"additional_title,omitempty"`
	AdditionalBody  string   `json:"additional_body,omitempty"`
	AdditionalImage string   `json:"additional_image,omitempty"`
}

type Submission struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Phone   string `json:"phone"`
	Subject string `json:"subject"`
	Message string `json:"message"`
}

type Receipt struct {
	PublicID    string    `json:"public_id"`
	Status      string    `json:"status"`
	SubmittedAt time.Time `json:"submitted_at"`
	Reused      bool      `json:"reused"`
}

type AdminQuery struct {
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

type AdminMessage struct {
	PublicID           string     `json:"public_id"`
	Name               string     `json:"name"`
	Email              string     `json:"email"`
	Phone              string     `json:"phone"`
	Subject            string     `json:"subject"`
	Message            string     `json:"message"`
	Status             string     `json:"status"`
	Reply              string     `json:"reply,omitempty"`
	ReplyDelivery      string     `json:"reply_delivery_status"`
	ReplyDeliveryError string     `json:"reply_delivery_error,omitempty"`
	SubmittedAt        time.Time  `json:"submitted_at"`
	RepliedAt          *time.Time `json:"replied_at,omitempty"`
	ReplyDeliveredAt   *time.Time `json:"reply_delivered_at,omitempty"`
}

type AdminPage struct {
	Items []AdminMessage
	Page  PageMetadata
}

type ReplyCommand struct {
	ActorID       string
	MessageID     string
	RequestID     string
	RequestHash   string
	Reply         string
	CorrelationID string
	IPAddress     string
	UserAgent     string
}

type DeleteCommand struct {
	ActorID       string
	MessageID     string
	RequestID     string
	CorrelationID string
	IPAddress     string
	UserAgent     string
}

type MutationReceipt struct {
	Message AdminMessage `json:"message"`
	Reused  bool         `json:"reused"`
}

type ReplyDelivery struct {
	MessageID string
	Email     string
	Name      string
	Subject   string
	Reply     string
	Attempts  int
}

type Repository interface {
	Settings(context.Context) (Settings, error)
	Submit(context.Context, string, string, string, Submission) (Receipt, error)
}

type AdminRepository interface {
	ListAdmin(context.Context, AdminQuery) (AdminPage, error)
	FindAdmin(context.Context, string) (AdminMessage, error)
	Reply(context.Context, ReplyCommand) (MutationReceipt, error)
	Delete(context.Context, DeleteCommand) (bool, error)
}

type ReplyDeliveryRepository interface {
	ClaimReply(context.Context, string, time.Time) (ReplyDelivery, error)
	MarkReplyDelivered(context.Context, string, string, time.Time) error
	MarkReplyFailed(context.Context, string, string, string, time.Time) error
}

type RateLimiter interface {
	Allow(context.Context, string, int64, time.Duration) (bool, time.Duration, error)
}
