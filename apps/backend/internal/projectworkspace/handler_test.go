package projectworkspace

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
	page    Page
	command CreateCommand
	result  CreateResult
	err     error
}

func (stub *repositoryStub) ListOwned(context.Context, string, int, int) (Page, error) {
	return stub.page, stub.err
}

func (stub *repositoryStub) Create(_ context.Context, command CreateCommand) (CreateResult, error) {
	stub.command = command
	return stub.result, stub.err
}

type authenticatorStub struct{ principal identity.Principal }

func (stub authenticatorStub) Authenticate(context.Context, string) (identity.Principal, string, error) {
	return stub.principal, "session", nil
}

func (stub authenticatorStub) AuthenticateMutation(context.Context, string, string) (identity.Principal, error) {
	return stub.principal, nil
}

func TestProjectWorkspaceRequiresSessionPermissionAndCSRF(t *testing.T) {
	accountID, key := uuid.NewString(), uuid.NewString()
	principal := identity.Principal{ID: accountID, Verified: true, ExpiresAt: time.Now().Add(time.Hour), Permissions: []string{projectsPermission}}
	project := Project{PublicID: uuid.NewString(), Title: "Projet QA", Visibility: "public", Status: "published"}
	repository := &repositoryStub{page: Page{Projects: []Project{project}, Page: PageMeta{CurrentPage: 1, LastPage: 1, PerPage: 12, Total: 1}}, result: CreateResult{Project: project}}
	auth := identity.NewMiddleware(authenticatorStub{principal: principal}, "session", "csrf")
	mux := http.NewServeMux()
	NewHandler(repository, auth, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)

	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/me/projects", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous list status=%d", response.Code)
	}

	request := httptest.NewRequest(http.MethodGet, "/api/v3/me/projects?page=1", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), project.PublicID) {
		t.Fatalf("list status=%d body=%s", response.Code, response.Body.String())
	}

	body := `{"title":" Projet QA ","summary":"Résumé","description":"Détails","cover_image":"/store/project.jpg","demo_url":"https://demo.example.test","repository_url":"https://code.example.test/repo","visibility":"public","looking_for_collaborators":true}`
	request = httptest.NewRequest(http.MethodPost, "/api/v3/me/projects", strings.NewReader(body))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("missing csrf status=%d", response.Code)
	}

	request = httptest.NewRequest(http.MethodPost, "/api/v3/me/projects", strings.NewReader(body))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	request.Header.Set("X-CSRF-Token", "csrf-token")
	request.Header.Set("Idempotency-Key", key)
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusCreated || repository.command.OwnerID != accountID || repository.command.IdempotencyKey != key || repository.command.Title != "Projet QA" || !repository.command.LookingForCollaborators {
		t.Fatalf("create status=%d command=%#v body=%s", response.Code, repository.command, response.Body.String())
	}
}

func TestProjectWorkspaceRejectsUnsafeURLsAndMissingPermission(t *testing.T) {
	principal := identity.Principal{ID: uuid.NewString(), Verified: true, ExpiresAt: time.Now().Add(time.Hour), Permissions: []string{projectsPermission}}
	repository := &repositoryStub{}
	auth := identity.NewMiddleware(authenticatorStub{principal: principal}, "session", "csrf")
	mux := http.NewServeMux()
	NewHandler(repository, auth, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	request := httptest.NewRequest(http.MethodPost, "/api/v3/me/projects", strings.NewReader(`{"title":"Projet","cover_image":"javascript:alert(1)","visibility":"public"}`))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	request.Header.Set("X-CSRF-Token", "csrf-token")
	request.Header.Set("Idempotency-Key", uuid.NewString())
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unsafe URL status=%d body=%s", response.Code, response.Body.String())
	}

	principal.Permissions = nil
	auth = identity.NewMiddleware(authenticatorStub{principal: principal}, "session", "csrf")
	mux = http.NewServeMux()
	NewHandler(repository, auth, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	request = httptest.NewRequest(http.MethodGet, "/api/v3/me/projects", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("missing permission status=%d", response.Code)
	}
}
