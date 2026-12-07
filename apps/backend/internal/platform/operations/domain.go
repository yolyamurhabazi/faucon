package operations

import (
	"context"
	"time"
)

const DefaultEventStream = "lms:v3:events"

type Repository interface {
	Snapshot(context.Context) (Snapshot, error)
}

// Snapshot deliberately contains aggregates only. Operational diagnostics
// must never expose event payloads, payment references, identities or secrets.
type Snapshot struct {
	Status      string            `json:"status"`
	GeneratedAt time.Time         `json:"generated_at"`
	Database    DatabaseHealth    `json:"database"`
	Redis       RedisHealth       `json:"redis"`
	Outbox      OutboxHealth      `json:"outbox"`
	Payments    PaymentHealth     `json:"payments"`
	Maintenance MaintenanceHealth `json:"maintenance"`
}

type DatabaseHealth struct {
	Status           string `json:"status"`
	MigrationVersion int64  `json:"migration_version"`
	SizeBytes        int64  `json:"size_bytes"`
	OpenConnections  int32  `json:"open_connections"`
	InUseConnections int32  `json:"in_use_connections"`
	IdleConnections  int32  `json:"idle_connections"`
	LatencyMS        int64  `json:"latency_ms"`
}

type RedisHealth struct {
	Status            string `json:"status"`
	LatencyMS         int64  `json:"latency_ms"`
	EventStreamLength int64  `json:"event_stream_length"`
}

type OutboxHealth struct {
	Pending              int64 `json:"pending"`
	Failed               int64 `json:"failed"`
	Locked               int64 `json:"locked"`
	OldestPendingSeconds int64 `json:"oldest_pending_seconds"`
	MaximumAttempts      int64 `json:"maximum_attempts"`
}

type PaymentHealth struct {
	WebhooksReceived               int64 `json:"webhooks_received"`
	WebhooksFailed                 int64 `json:"webhooks_failed"`
	ReconciliationsRequiringReview int64 `json:"reconciliations_requiring_review"`
	PayoutsRequested               int64 `json:"payouts_requested"`
}

type MaintenanceHealth struct {
	ExpiredIdempotencyKeys int64 `json:"expired_idempotency_keys"`
}
