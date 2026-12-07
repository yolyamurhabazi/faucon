package messaging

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
	workspace   Workspace
	sendCommand SendCommand
	sendResult  SendResult
	err         error
}

func (stub *repositoryStub) Workspace(context.Context, string, string, string, int) (Workspace, error) {
	return stub.workspace, stub.err
}
func (stub *repositoryStub) Conversation(context.Context, string, string, string, int) (Conversation, error) {
	return Conversation{}, stub.err
}
func (stub *repositoryStub) UnreadCount(context.Context, string) (int, error) { return 0, stub.err }
func (stub *repositoryStub) Recipients(context.Context, string, string, int) (RecipientPage, error) {
	return RecipientPage{}, stub.err
}
func (stub *repositoryStub) StartDirect(context.Context, string, string) (Conversation, error) {
	return Conversation{}, stub.err
}
func (stub *repositoryStub) Send(_ context.Context, command SendCommand) (SendResult, error) {
	stub.sendCommand = command
	return stub.sendResult, stub.err
}
func (stub *repositoryStub) MarkRead(context.Context, string, string) error { return stub.err }
func (stub *repositoryStub) MarkAllRead(context.Context, string) error      { return stub.err }
func (stub *repositoryStub) UpdatePreferences(context.Context, string, string, PreferenceCommand) (Conversation, error) {
	return Conversation{}, stub.err
}
func (stub *repositoryStub) SearchMessages(context.Context, string, string, string, int) ([]Message, error) {
	return []Message{}, stub.err
}

type authenticatorStub struct{ principal identity.Principal }

func (stub authenticatorStub) Authenticate(context.Context, string) (identity.Principal, string, error) {
	return stub.principal, "session", nil
}
func (stub authenticatorStub) AuthenticateMutation(context.Context, string, string) (identity.Principal, error) {
	return stub.principal, nil
}

func TestMessagingRoutesRequirePermissionSessionAndCSRF(t *testing.T) {
	accountID, conversationID, key := uuid.NewString(), uuid.NewString(), uuid.NewString()
	principal := identity.Principal{ID: accountID, Verified: true, ExpiresAt: time.Now().Add(time.Hour), Permissions: []string{messagingPermission}}
	repository := &repositoryStub{workspace: Workspace{Conversations: []Conversation{}}, sendResult: SendResult{Message: Message{PublicID: uuid.NewString(), Body: "Bonjour", Mine: true}}}
	auth := identity.NewMiddleware(authenticatorStub{principal: principal}, "session", "csrf")
	mux := http.NewServeMux()
	NewHandler(repository, auth, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)

	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/me/conversations", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous workspace status=%d", response.Code)
	}

	request := httptest.NewRequest(http.MethodGet, "/api/v3/me/conversations", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("workspace status=%d cache=%q body=%s", response.Code, response.Header().Get("Cache-Control"), response.Body.String())
	}

	request = httptest.NewRequest(http.MethodPost, "/api/v3/me/conversations/"+conversationID+"/messages", strings.NewReader(`{"body":"Bonjour"}`))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("missing csrf status=%d", response.Code)
	}

	request = httptest.NewRequest(http.MethodPost, "/api/v3/me/conversations/"+conversationID+"/messages", strings.NewReader(`{"body":" Bonjour ","reply_to_legacy_id":42}`))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	request.Header.Set("X-CSRF-Token", "csrf-token")
	request.Header.Set("Idempotency-Key", key)
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusCreated || repository.sendCommand.SenderID != accountID || repository.sendCommand.ConversationID != conversationID || repository.sendCommand.IdempotencyKey != key || repository.sendCommand.Body != "Bonjour" || repository.sendCommand.ReplyToLegacyID == nil || *repository.sendCommand.ReplyToLegacyID != 42 {
		t.Fatalf("send status=%d command=%#v body=%s", response.Code, repository.sendCommand, response.Body.String())
	}
}

func TestMessagingRoutesRejectMissingPermissionAndHideInternalErrors(t *testing.T) {
	principal := identity.Principal{ID: uuid.NewString(), Verified: true, ExpiresAt: time.Now().Add(time.Hour)}
	repository := &repositoryStub{err: ErrBlocked}
	auth := identity.NewMiddleware(authenticatorStub{principal: principal}, "session", "csrf")
	mux := http.NewServeMux()
	NewHandler(repository, auth, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	request := httptest.NewRequest(http.MethodGet, "/api/v3/me/conversations", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("permission status=%d body=%s", response.Code, response.Body.String())
	}

	principal.Permissions = []string{messagingPermission}
	repository.err = errors.New("database credential must remain private")
	auth = identity.NewMiddleware(authenticatorStub{principal: principal}, "session", "csrf")
	mux = http.NewServeMux()
	NewHandler(repository, auth, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	request = httptest.NewRequest(http.MethodGet, "/api/v3/me/conversations", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusInternalServerError || strings.Contains(response.Body.String(), "credential") {
		t.Fatalf("internal error status=%d body=%s", response.Code, response.Body.String())
	}
}
