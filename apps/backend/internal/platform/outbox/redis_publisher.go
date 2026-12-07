package outbox

import (
	"context"
	"fmt"
	"strings"

	"github.com/redis/go-redis/v9"
)

type RedisStreamPublisher struct {
	client    *redis.Client
	stream    string
	maxLength int64
}

func NewRedisStreamPublisher(client *redis.Client, stream string, maxLength int64) (*RedisStreamPublisher, error) {
	stream = strings.TrimSpace(stream)
	if client == nil || stream == "" || maxLength < 1000 {
		return nil, fmt.Errorf("invalid Redis outbox publisher configuration")
	}
	return &RedisStreamPublisher{client: client, stream: stream, maxLength: maxLength}, nil
}

func (publisher *RedisStreamPublisher) Publish(ctx context.Context, event Event) error {
	if strings.TrimSpace(event.ID) == "" || strings.TrimSpace(event.EventType) == "" {
		return fmt.Errorf("invalid outbox event")
	}
	_, err := publisher.client.XAdd(ctx, &redis.XAddArgs{
		Stream: publisher.stream,
		MaxLen: publisher.maxLength,
		Approx: true,
		Values: map[string]any{
			"event_id":       event.ID,
			"event_type":     event.EventType,
			"aggregate_type": event.AggregateType,
			"aggregate_id":   event.AggregateID,
			"payload":        string(event.Payload),
			"metadata":       string(event.Metadata),
			"occurred_at":    event.OccurredAt.UTC().Format("2006-01-02T15:04:05.999999999Z07:00"),
		},
	}).Result()
	if err != nil {
		return fmt.Errorf("publish outbox event to Redis stream: %w", err)
	}
	return nil
}
