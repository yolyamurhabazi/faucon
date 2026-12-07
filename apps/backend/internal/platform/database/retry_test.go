package database

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestRetrySerializableRetriesOnlyTransactionConflicts(t *testing.T) {
	attempts := 0
	value, err := RetrySerializable(context.Background(), func() (string, error) {
		attempts++
		if attempts < 3 {
			return "", &pgconn.PgError{Code: "40001"}
		}
		return "ready", nil
	})
	if err != nil || value != "ready" || attempts != 3 {
		t.Fatalf("value=%q attempts=%d err=%v", value, attempts, err)
	}
}
