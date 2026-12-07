package professional

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

type dashboardRepositoryStub struct {
	dashboard Dashboard
	accountID string
	err       error
}

func (stub *dashboardRepositoryStub) LoadDashboard(_ context.Context, accountID, _ string) (Dashboard, error) {
	stub.accountID = accountID
	return stub.dashboard, stub.err
}

type dashboardAuthenticatorStub struct{ principal identity.Principal }

func (stub dashboardAuthenticatorStub) Authenticate(context.Context, string) (identity.Principal, string, error) {
	return stub.principal, "session", nil
}

func (stub dashboardAuthenticatorStub) AuthenticateMutation(context.Context, string, string) (identity.Principal, error) {
	return stub.principal, nil
}

func TestProfessionalDashboardRequiresVerifiedSessionAndPermission(t *testing.T) {
	accountID := uuid.NewString()
	principal := identity.Principal{ID: accountID, Verified: true, ExpiresAt: time.Now().Add(time.Hour), Permissions: []string{dashboardPermission}}
	repository := &dashboardRepositoryStub{dashboard: Dashboard{Account: DashboardAccount{PublicID: accountID, DisplayName: "Ada"}, Skills: []DashboardSkill{}, Projects: []DashboardProject{}, JobSuggestions: []DashboardJobSuggestion{}, ApplicationStats: []DashboardStatusCount{}}}
	handler := NewHandler(&repositoryStub{}, slog.New(slog.NewTextHandler(io.Discard, nil))).EnableDashboard(repository, identity.NewMiddleware(dashboardAuthenticatorStub{principal: principal}, "session", "csrf"))
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/me/professional/dashboard", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous status=%d", response.Code)
	}

	request := httptest.NewRequest(http.MethodGet, "/api/v3/me/professional/dashboard", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || repository.accountID != accountID || !strings.Contains(response.Body.String(), "Ada") || response.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("dashboard status=%d account=%s cache=%s body=%s", response.Code, repository.accountID, response.Header().Get("Cache-Control"), response.Body.String())
	}

	principal.Permissions = nil
	handler = NewHandler(&repositoryStub{}, slog.New(slog.NewTextHandler(io.Discard, nil))).EnableDashboard(repository, identity.NewMiddleware(dashboardAuthenticatorStub{principal: principal}, "session", "csrf"))
	mux = http.NewServeMux()
	handler.RegisterRoutes(mux)
	request = httptest.NewRequest(http.MethodGet, "/api/v3/me/professional/dashboard", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("missing permission status=%d", response.Code)
	}
}
