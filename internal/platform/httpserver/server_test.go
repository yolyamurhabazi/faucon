package httpserver

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"lms.local/platform/internal/platform/config"
)

type readinessStub struct {
	statuses map[string]string
	ready    bool
}

func (stub readinessStub) Readiness(_ context.Context) (map[string]string, bool) {
	return stub.statuses, stub.ready
}

func TestLivenessEndpoint(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := New(config.Config{
		ServiceName: "test-api",
		Version:     "test-version",
		Environment: "test",
	}, logger, readinessStub{
		statuses: map[string]string{"postgres": "ready", "redis": "ready"},
		ready:    true,
	})

	request := httptest.NewRequest(http.MethodGet, "/health/live", nil)
	response := httptest.NewRecorder()

	server.Handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, response.Code)
	}

	var payload responseEnvelope
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if !payload.Success {
		t.Fatal("expected a successful response")
	}

	if response.Header().Get("X-Request-ID") == "" {
		t.Fatal("expected a request id header")
	}

	if response.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("expected security headers")
	}
}

func TestUnknownRouteReturnsNotFound(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := New(config.Config{ServiceName: "test-api"}, logger, nil)
	request := httptest.NewRequest(http.MethodGet, "/missing", nil)
	response := httptest.NewRecorder()

	server.Handler.ServeHTTP(response, request)

	if response.Code != http.StatusNotFound {
		t.Fatalf("expected status %d, got %d", http.StatusNotFound, response.Code)
	}
}

func TestReadinessEndpointReturnsUnavailableWhenDependencyFails(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := New(config.Config{ServiceName: "test-api"}, logger, readinessStub{
		statuses: map[string]string{"postgres": "ready", "redis": "unavailable"},
		ready:    false,
	})
	request := httptest.NewRequest(http.MethodGet, "/health/ready", nil)
	response := httptest.NewRecorder()

	server.Handler.ServeHTTP(response, request)

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected status %d, got %d", http.StatusServiceUnavailable, response.Code)
	}
}
