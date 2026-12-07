package operations

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"lms.local/platform/internal/identity"
)

type repositoryStub struct {
	snapshot Snapshot
	called   bool
}

func (stub *repositoryStub) Snapshot(context.Context) (Snapshot, error) {
	stub.called = true
	return stub.snapshot, nil
}

type authenticatorStub struct{ principal identity.Principal }

func (stub authenticatorStub) Authenticate(context.Context, string) (identity.Principal, string, error) {
	return stub.principal, "csrf-token", nil
}

func (stub authenticatorStub) AuthenticateMutation(context.Context, string, string) (identity.Principal, error) {
	return stub.principal, nil
}

func TestOperationalHealthRequiresStrictAdministratorRole(t *testing.T) {
	repository := &repositoryStub{}
	mux := testMux(repository, identity.Principal{ID: "10000000-0000-4000-8000-000000000001", Verified: true, Roles: []string{"teacher"}, Permissions: []string{"admin_general_dashboard_show"}})
	response := requestHealth(mux)
	if response.Code != http.StatusForbidden || repository.called {
		t.Fatalf("non-admin access=%d called=%t body=%s", response.Code, repository.called, response.Body.String())
	}
}

func TestOperationalHealthReturnsPrivacySafeAggregates(t *testing.T) {
	repository := &repositoryStub{snapshot: Snapshot{Status: "attention", GeneratedAt: time.Unix(1, 0).UTC(), Database: DatabaseHealth{Status: "ready", MigrationVersion: 78}, Redis: RedisHealth{Status: "ready", EventStreamLength: 4}, Outbox: OutboxHealth{Pending: 2}, Payments: PaymentHealth{WebhooksFailed: 1}}}
	mux := testMux(repository, identity.Principal{ID: "10000000-0000-4000-8000-000000000001", Verified: true, Roles: []string{"admin"}})
	response := requestHealth(mux)
	body := response.Body.String()
	if response.Code != http.StatusOK || !repository.called || !strings.Contains(body, `"migration_version":78`) || !strings.Contains(body, `"status":"attention"`) {
		t.Fatalf("admin access=%d called=%t body=%s", response.Code, repository.called, body)
	}
	for _, forbidden := range []string{"payload", "provider_reference", "email", "password"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("response exposed forbidden field %q: %s", forbidden, body)
		}
	}
}

func TestOperationalStatusClassification(t *testing.T) {
	base := Snapshot{Database: DatabaseHealth{Status: "ready"}, Redis: RedisHealth{Status: "ready"}}
	if operationalStatus(base) != "healthy" {
		t.Fatal("expected healthy snapshot")
	}
	base.Outbox.OldestPendingSeconds = 301
	if operationalStatus(base) != "attention" {
		t.Fatal("expected attention snapshot")
	}
	base.Redis.Status = "unavailable"
	if operationalStatus(base) != "degraded" {
		t.Fatal("expected degraded snapshot")
	}
}

func testMux(repository Repository, principal identity.Principal) *http.ServeMux {
	mux := http.NewServeMux()
	auth := identity.NewMiddleware(authenticatorStub{principal: principal}, "session", "csrf")
	NewHandler(repository, auth, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	return mux
}

func requestHealth(handler http.Handler) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, "/api/v3/admin/operations/health", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}
