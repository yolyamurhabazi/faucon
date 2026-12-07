package notifications

import (
	"context"
	"errors"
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
	page           Page
	item           Item
	unread         int
	updated        int64
	accountID      string
	notificationID string
	err            error
}

func (stub *repositoryStub) List(_ context.Context, query Query) (Page, error) {
	stub.accountID = query.AccountID
	return stub.page, stub.err
}

func (stub *repositoryStub) UnreadCount(_ context.Context, accountID string) (int, error) {
	stub.accountID = accountID
	return stub.unread, stub.err
}

func (stub *repositoryStub) MarkRead(_ context.Context, accountID, notificationID string) (Item, error) {
	stub.accountID, stub.notificationID = accountID, notificationID
	return stub.item, stub.err
}

func (stub *repositoryStub) MarkAllRead(_ context.Context, accountID string) (int64, error) {
	stub.accountID = accountID
	return stub.updated, stub.err
}

func (stub *repositoryStub) Dismiss(_ context.Context, accountID, notificationID string) error {
	stub.accountID, stub.notificationID = accountID, notificationID
	return stub.err
}

type authenticatorStub struct{ principal identity.Principal }

func (stub authenticatorStub) Authenticate(context.Context, string) (identity.Principal, string, error) {
	return stub.principal, "session", nil
}

func (stub authenticatorStub) AuthenticateMutation(context.Context, string, string) (identity.Principal, error) {
	return stub.principal, nil
}

func TestNotificationRoutesRequirePermissionSessionAndCSRF(t *testing.T) {
	accountID, notificationID := uuid.NewString(), uuid.NewString()
	repository := &repositoryStub{
		page: Page{Items: []Item{}, Pagination: PageMeta{CurrentPage: 1, PerPage: 20, LastPage: 1}},
		item: Item{PublicID: notificationID, Read: true},
	}
	principal := identity.Principal{
		ID:          accountID,
		Verified:    true,
		ExpiresAt:   time.Now().Add(time.Hour),
		Permissions: []string{"panel_notifications_lists"},
	}
	auth := identity.NewMiddleware(authenticatorStub{principal: principal}, "session", "csrf")
	mux := http.NewServeMux()
	NewHandler(repository, auth, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)

	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/me/notifications", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous list status=%d", response.Code)
	}

	request := httptest.NewRequest(http.MethodGet, "/api/v3/me/notifications?status=unread", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "private, no-store" || repository.accountID != accountID {
		t.Fatalf("list status=%d account=%q cache=%q body=%s", response.Code, repository.accountID, response.Header().Get("Cache-Control"), response.Body.String())
	}

	request = httptest.NewRequest(http.MethodPost, "/api/v3/me/notifications/"+notificationID+"/read", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("missing csrf status=%d body=%s", response.Code, response.Body.String())
	}

	request = httptest.NewRequest(http.MethodPost, "/api/v3/me/notifications/"+notificationID+"/read", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	request.Header.Set("X-CSRF-Token", "csrf-token")
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || repository.notificationID != notificationID {
		t.Fatalf("read status=%d notification=%q body=%s", response.Code, repository.notificationID, response.Body.String())
	}
}

func TestNotificationRoutesRejectMissingPermissionAndHideInternalErrors(t *testing.T) {
	principal := identity.Principal{ID: uuid.NewString(), Verified: true, ExpiresAt: time.Now().Add(time.Hour)}
	repository := &repositoryStub{}
	auth := identity.NewMiddleware(authenticatorStub{principal: principal}, "session", "csrf")
	mux := http.NewServeMux()
	NewHandler(repository, auth, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	request := httptest.NewRequest(http.MethodGet, "/api/v3/me/notifications", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("missing permission status=%d body=%s", response.Code, response.Body.String())
	}

	principal.Permissions = []string{"panel_notifications_lists"}
	repository.err = errors.New("database credential must remain private")
	auth = identity.NewMiddleware(authenticatorStub{principal: principal}, "session", "csrf")
	mux = http.NewServeMux()
	NewHandler(repository, auth, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	request = httptest.NewRequest(http.MethodGet, "/api/v3/me/notifications", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusInternalServerError || strings.Contains(response.Body.String(), "credential") {
		t.Fatalf("internal error status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestNotificationRoutesValidateStatusAndIdentifiers(t *testing.T) {
	principal := identity.Principal{ID: uuid.NewString(), Verified: true, ExpiresAt: time.Now().Add(time.Hour), Permissions: []string{"panel_notifications_lists"}}
	repository := &repositoryStub{}
	auth := identity.NewMiddleware(authenticatorStub{principal: principal}, "session", "csrf")
	mux := http.NewServeMux()
	NewHandler(repository, auth, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)

	request := httptest.NewRequest(http.MethodGet, "/api/v3/me/notifications?status=private", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid status code=%d body=%s", response.Code, response.Body.String())
	}

	request = httptest.NewRequest(http.MethodPost, "/api/v3/me/notifications/not-a-uuid/dismiss", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	request.Header.Set("X-CSRF-Token", "csrf-token")
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusNotFound {
		t.Fatalf("invalid identifier code=%d body=%s", response.Code, response.Body.String())
	}

	request = httptest.NewRequest(http.MethodPost, "/api/v3/me/notifications/legacy:710071/read", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	request.Header.Set("X-CSRF-Token", "csrf-token")
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || repository.notificationID != "legacy:710071" {
		t.Fatalf("legacy identifier code=%d identifier=%q body=%s", response.Code, repository.notificationID, response.Body.String())
	}

	request = httptest.NewRequest(http.MethodPost, "/api/v3/me/notifications/legacy:invalid/read", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	request.Header.Set("X-CSRF-Token", "csrf-token")
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusNotFound {
		t.Fatalf("invalid legacy identifier code=%d body=%s", response.Code, response.Body.String())
	}
}
