package relationships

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

type repositoryStub struct {
	workspace Workspace
	action    Action
	actor     string
	target    string
}

func (stub *repositoryStub) Load(context.Context, string) (Workspace, error) {
	return stub.workspace, nil
}
func (stub *repositoryStub) Request(_ context.Context, actor, target, _ string) (Action, error) {
	stub.actor, stub.target = actor, target
	return stub.action, nil
}
func (stub *repositoryStub) Respond(context.Context, string, string, string, string) (Action, error) {
	return stub.action, nil
}
func (stub *repositoryStub) Disconnect(context.Context, string, string, string) (Action, error) {
	return stub.action, nil
}
func (stub *repositoryStub) ToggleFollow(context.Context, string, string, string) (Action, error) {
	return stub.action, nil
}
func (stub *repositoryStub) Block(context.Context, string, string, string, string) (Action, error) {
	return stub.action, nil
}
func (stub *repositoryStub) Unblock(context.Context, string, string, string) (Action, error) {
	return stub.action, nil
}

type authenticatorStub struct{ principal identity.Principal }

func (stub authenticatorStub) Authenticate(context.Context, string) (identity.Principal, string, error) {
	return stub.principal, "session", nil
}
func (stub authenticatorStub) AuthenticateMutation(context.Context, string, string) (identity.Principal, error) {
	return stub.principal, nil
}

func TestNetworkRoutesRequireSessionPermissionAndCSRF(t *testing.T) {
	accountID, targetID := uuid.NewString(), uuid.NewString()
	principal := identity.Principal{ID: accountID, Verified: true, ExpiresAt: time.Now().Add(time.Hour), Permissions: []string{networkPermission}}
	repository := &repositoryStub{workspace: Workspace{Incoming: []Relationship{}}, action: Action{PublicID: uuid.NewString(), Status: "pending", Active: true, Created: true}}
	auth := identity.NewMiddleware(authenticatorStub{principal: principal}, "session", "csrf")
	mux := http.NewServeMux()
	NewHandler(repository, auth, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)

	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/me/network", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous=%d", response.Code)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/v3/me/network/connections/"+targetID, strings.NewReader(`{}`))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("missing csrf=%d", response.Code)
	}

	request = httptest.NewRequest(http.MethodPost, "/api/v3/me/network/connections/"+targetID, strings.NewReader(`{}`))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	request.Header.Set("X-CSRF-Token", "csrf-token")
	request.Header.Set("Idempotency-Key", uuid.NewString())
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusCreated || repository.actor != accountID || repository.target != targetID {
		t.Fatalf("create=%d actor=%s target=%s body=%s", response.Code, repository.actor, repository.target, response.Body.String())
	}
}

func TestNetworkRoutesValidateDecisionsAndPermission(t *testing.T) {
	principal := identity.Principal{ID: uuid.NewString(), Verified: true, ExpiresAt: time.Now().Add(time.Hour), Permissions: []string{networkPermission}}
	auth := identity.NewMiddleware(authenticatorStub{principal: principal}, "session", "csrf")
	mux := http.NewServeMux()
	NewHandler(&repositoryStub{}, auth, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	request := httptest.NewRequest(http.MethodPost, "/api/v3/me/network/connections/"+uuid.NewString()+"/respond", strings.NewReader(`{"action":"unknown"}`))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	request.Header.Set("X-CSRF-Token", "csrf-token")
	request.Header.Set("Idempotency-Key", uuid.NewString())
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("decision=%d", response.Code)
	}

	principal.Permissions = nil
	auth = identity.NewMiddleware(authenticatorStub{principal: principal}, "session", "csrf")
	mux = http.NewServeMux()
	NewHandler(&repositoryStub{}, auth, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	request = httptest.NewRequest(http.MethodGet, "/api/v3/me/network", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("permission=%d", response.Code)
	}
}
