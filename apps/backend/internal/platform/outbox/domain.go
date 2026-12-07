package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

var ErrLeaseLost = errors.New("outbox delivery lease lost")

// Event is the immutable public portion of a transactional outbox record.
// Payloads are transported internally but must never be written to worker logs.
type Event struct {
	ID            string          `json:"id"`
	AggregateType string          `json:"aggregate_type"`
	AggregateID   string          `json:"aggregate_id"`
	EventType     string          `json:"event_type"`
	Payload       json.RawMessage `json:"payload"`
	Metadata      json.RawMessage `json:"metadata"`
	OccurredAt    time.Time       `json:"occurred_at"`
	Attempts      int             `json:"attempts"`
}

type Repository interface {
	Claim(context.Context, string, int, time.Duration) ([]Event, error)
	MarkPublished(context.Context, string, string) error
	MarkFailed(context.Context, string, string, string, time.Duration, bool) error
}

type Publisher interface {
	Publish(context.Context, Event) error
}

type BatchResult struct {
	Claimed   int `json:"claimed"`
	Published int `json:"published"`
	Retried   int `json:"retried"`
	Failed    int `json:"failed"`
}
