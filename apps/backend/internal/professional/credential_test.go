package professional

import (
	"testing"
	"time"
)

func TestCredentialTimestampRepresentations(t *testing.T) {
	value := time.Date(2026, time.August, 19, 11, 5, 5, 0, time.UTC)
	if got := iso8601(value); got != "2026-08-19T11:05:05+00:00" {
		t.Fatalf("UTC timestamp=%s", got)
	}
	if got := legacyISO8601(value); got != "2026-08-19T13:05:05+00:00" {
		t.Fatalf("legacy timestamp=%s", got)
	}
}
