package cdc

import "testing"

func TestHeartbeatDetailsRejectSensitiveKeys(t *testing.T) {
	for _, key := range []string{"password", "source_secret", "row_payload", "credentials"} {
		if _, err := safeDetails(map[string]any{key: "private"}); err == nil {
			t.Fatalf("sensitive heartbeat detail %q was accepted", key)
		}
	}
	if _, err := safeDetails(map[string]any{"stream": "mysql-primary", "events": 3}); err != nil {
		t.Fatal(err)
	}
}
