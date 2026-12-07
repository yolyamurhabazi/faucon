package database

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// RetrySerializable replays a side-effect-free transactional closure when
// PostgreSQL aborts it to preserve serializability or resolve a deadlock. The
// closure must keep every durable side effect inside the database transaction.
func RetrySerializable[T any](ctx context.Context, operation func() (T, error)) (T, error) {
	const maximumAttempts = 8
	var result T
	var err error
	for attempt := 0; attempt < maximumAttempts; attempt++ {
		result, err = operation()
		if err == nil || !IsRetryableTransactionError(err) {
			return result, err
		}
		delay := time.Duration(5*(1<<attempt)) * time.Millisecond
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return result, ctx.Err()
		case <-timer.C:
		}
	}
	return result, err
}

func IsRetryableTransactionError(err error) bool {
	var postgresError *pgconn.PgError
	return errors.As(err, &postgresError) && (postgresError.Code == "40001" || postgresError.Code == "40P01")
}
