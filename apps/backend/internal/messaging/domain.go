package messaging

import (
	"context"
	"errors"
)

var (
	ErrConversationNotFound = errors.New("conversation not found")
	ErrMessageNotFound      = errors.New("message not found")
	ErrRecipientNotFound    = errors.New("recipient not found")
	ErrBlocked              = errors.New("messaging blocked")
	ErrCannotMessage        = errors.New("messaging relationship required")
	ErrInvalidCursor        = errors.New("invalid cursor")
)

type Participant struct {
	PublicID          string `json:"public_id"`
	Username          string `json:"username,omitempty"`
	DisplayName       string `json:"display_name"`
	Avatar            string `json:"avatar,omitempty"`
	PortfolioSlug     string `json:"portfolio_slug,omitempty"`
	ProfessionalTitle string `json:"professional_title,omitempty"`
}

type MessageReference struct {
	PublicID string `json:"public_id"`
	Body     string `json:"body"`
}

type Message struct {
	PublicID string            `json:"public_id"`
	Body     string            `json:"body"`
	Type     string            `json:"type"`
	SentAt   string            `json:"sent_at"`
	Mine     bool              `json:"mine"`
	Sender   *Participant      `json:"sender,omitempty"`
	ReplyTo  *MessageReference `json:"reply_to,omitempty"`
}

type Conversation struct {
	PublicID     string        `json:"public_id"`
	Title        string        `json:"title"`
	Avatar       string        `json:"avatar,omitempty"`
	LastMessage  string        `json:"last_message,omitempty"`
	UpdatedAt    string        `json:"updated_at"`
	Unread       int           `json:"unread"`
	Type         string        `json:"type"`
	Muted        bool          `json:"muted"`
	Archived     bool          `json:"archived"`
	Participants []Participant `json:"participants"`
	Messages     []Message     `json:"messages,omitempty"`
	HasMore      bool          `json:"has_more,omitempty"`
	NextBefore   string        `json:"next_before,omitempty"`
}

type Workspace struct {
	Conversations      []Conversation `json:"conversations"`
	ActiveConversation *Conversation  `json:"active_conversation,omitempty"`
	UnreadTotal        int            `json:"unread_total"`
	NextCursor         string         `json:"next_cursor,omitempty"`
}

type RecipientPage struct {
	Recipients []Participant `json:"recipients"`
}

type PreferenceCommand struct {
	Muted    *bool
	Archived *bool
}

type SendCommand struct {
	ConversationID  string
	SenderID        string
	Body            string
	ReplyToID       string
	ReplyToLegacyID *int64
	IdempotencyKey  string
}

type SendResult struct {
	Message Message `json:"message"`
	Reused  bool    `json:"reused"`
}

type Repository interface {
	Workspace(context.Context, string, string, string, int) (Workspace, error)
	Conversation(context.Context, string, string, string, int) (Conversation, error)
	UnreadCount(context.Context, string) (int, error)
	Recipients(context.Context, string, string, int) (RecipientPage, error)
	StartDirect(context.Context, string, string) (Conversation, error)
	Send(context.Context, SendCommand) (SendResult, error)
	MarkRead(context.Context, string, string) error
	MarkAllRead(context.Context, string) error
	UpdatePreferences(context.Context, string, string, PreferenceCommand) (Conversation, error)
	SearchMessages(context.Context, string, string, string, int) ([]Message, error)
}
