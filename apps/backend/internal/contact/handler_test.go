package contact

import (
	"context"
	"encoding/json"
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
	settings Settings
	receipt  Receipt
	input    Submission
	request  string
	hash     string
	err      error
}

type adminRepositoryStub struct {
	page    AdminPage
	item    AdminMessage
	reply   ReplyCommand
	deleted DeleteCommand
	err     error
}

func (stub *adminRepositoryStub) ListAdmin(context.Context, AdminQuery) (AdminPage, error) {
	return stub.page, stub.err
}
func (stub *adminRepositoryStub) FindAdmin(context.Context, string) (AdminMessage, error) {
	return stub.item, stub.err
}
func (stub *adminRepositoryStub) Reply(_ context.Context, command ReplyCommand) (MutationReceipt, error) {
	stub.reply = command
	return MutationReceipt{Message: stub.item}, stub.err
}
func (stub *adminRepositoryStub) Delete(_ context.Context, command DeleteCommand) (bool, error) {
	stub.deleted = command
	return false, stub.err
}

type contactAuthenticatorStub struct{ principal identity.Principal }

func (stub contactAuthenticatorStub) Authenticate(context.Context, string) (identity.Principal, string, error) {
	return stub.principal, "session", nil
}
func (stub contactAuthenticatorStub) AuthenticateMutation(context.Context, string, string) (identity.Principal, error) {
	return stub.principal, nil
}

func (stub *repositoryStub) Settings(context.Context) (Settings, error) {
	return stub.settings, stub.err
}
func (stub *repositoryStub) Submit(_ context.Context, _, requestID, requestHash string, input Submission) (Receipt, error) {
	stub.request, stub.hash, stub.input = requestID, requestHash, input
	return stub.receipt, stub.err
}

type limiterStub struct {
	allowed bool
	retry   time.Duration
	err     error
	key     string
}

func (stub *limiterStub) Allow(_ context.Context, key string, _ int64, _ time.Duration) (bool, time.Duration, error) {
	stub.key = key
	return stub.allowed, stub.retry, stub.err
}

func contactTestHandler(repository Repository, limiter RateLimiter, now time.Time) (*Handler, http.Handler) {
	handler := &Handler{repository: repository, limiter: limiter, logger: slog.New(slog.NewTextHandler(io.Discard, nil)), pepper: []byte("test-contact-pepper-at-least-32-bytes"), webOrigin: "http://localhost:3000", now: func() time.Time { return now }}
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)
	return handler, mux
}

func TestSettingsIssuesSignedContactFormToken(t *testing.T) {
	now := time.Date(2026, time.October, 22, 10, 0, 0, 0, time.UTC)
	handler, mux := contactTestHandler(&repositoryStub{settings: Settings{PhoneNumbers: []string{"+243 000"}, MapZoom: 12}}, &limiterStub{allowed: true}, now)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/contact", nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"phone_numbers":["+243 000"]`) {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	var payload struct {
		Data struct {
			FormToken string `json:"form_token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil || payload.Data.FormToken == "" {
		t.Fatalf("invalid settings payload: %v %s", err, response.Body.String())
	}
	handler.now = func() time.Time { return now }
	if !handler.validFormToken(payload.Data.FormToken) {
		t.Fatal("fresh signed form token was rejected")
	}
}

func TestContactSubmissionIsValidatedAndIdempotent(t *testing.T) {
	now := time.Date(2026, time.October, 22, 10, 0, 3, 0, time.UTC)
	repository := &repositoryStub{receipt: Receipt{PublicID: "10000000-0000-4000-8000-000000000001", Status: "pending", SubmittedAt: now}}
	limiter := &limiterStub{allowed: true}
	handler, mux := contactTestHandler(repository, limiter, now)
	token := handler.formToken(now.Add(-3 * time.Second))
	body := `{"name":"  Aubin Test  ","email":"AUBIN@example.test","phone":"+243 800 000 000","subject":" Assistance plateforme ","message":" Je souhaite obtenir davantage d'informations. ","form_token":"` + token + `","website":""}`
	request := httptest.NewRequest(http.MethodPost, "/api/v3/contact", strings.NewReader(body))
	request.Header.Set("Origin", "http://localhost:3000")
	request.Header.Set("Idempotency-Key", "20000000-0000-4000-8000-000000000002")
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusCreated || repository.request == "" || repository.hash == "" || repository.input.Email != "aubin@example.test" || limiter.key == "" {
		t.Fatalf("status=%d input=%#v request=%q rate=%q body=%s", response.Code, repository.input, repository.request, limiter.key, response.Body.String())
	}
}

func TestContactSubmissionRejectsCrossOriginSpamAndInvalidFields(t *testing.T) {
	now := time.Date(2026, time.October, 22, 10, 0, 3, 0, time.UTC)
	handler, mux := contactTestHandler(&repositoryStub{}, &limiterStub{allowed: true}, now)
	token := handler.formToken(now.Add(-3 * time.Second))
	request := httptest.NewRequest(http.MethodPost, "/api/v3/contact", strings.NewReader(`{"name":"A","email":"bad","phone":"x","subject":"x","message":"short","form_token":"`+token+`"}`))
	request.Header.Set("Origin", "https://attacker.example")
	request.Header.Set("Idempotency-Key", "20000000-0000-4000-8000-000000000002")
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("cross-origin status=%d body=%s", response.Code, response.Body.String())
	}
	request = httptest.NewRequest(http.MethodPost, "/api/v3/contact", strings.NewReader(`{"name":"A","email":"bad","phone":"x","subject":"x","message":"short","form_token":"`+token+`"}`))
	request.Header.Set("Origin", "http://localhost:3000")
	request.Header.Set("Idempotency-Key", "20000000-0000-4000-8000-000000000002")
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"fields"`) {
		t.Fatalf("validation status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestContactSubmissionRateLimitAndConflict(t *testing.T) {
	now := time.Date(2026, time.October, 22, 10, 0, 3, 0, time.UTC)
	validBody := func(token string) string {
		return `{"name":"Aubin Test","email":"aubin@example.test","phone":"+243800000000","subject":"Assistance","message":"Un message de contact suffisamment long.","form_token":"` + token + `"}`
	}
	handler, mux := contactTestHandler(&repositoryStub{}, &limiterStub{allowed: false, retry: 5 * time.Minute}, now)
	request := httptest.NewRequest(http.MethodPost, "/api/v3/contact", strings.NewReader(validBody(handler.formToken(now.Add(-3*time.Second)))))
	request.Header.Set("Origin", "http://localhost:3000")
	request.Header.Set("Idempotency-Key", "20000000-0000-4000-8000-000000000002")
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusTooManyRequests || response.Header().Get("Retry-After") == "" {
		t.Fatalf("rate status=%d retry=%q body=%s", response.Code, response.Header().Get("Retry-After"), response.Body.String())
	}

	handler, mux = contactTestHandler(&repositoryStub{err: ErrIdempotencyConflict}, &limiterStub{allowed: true}, now)
	request = httptest.NewRequest(http.MethodPost, "/api/v3/contact", strings.NewReader(validBody(handler.formToken(now.Add(-3*time.Second)))))
	request.Header.Set("Origin", "http://localhost:3000")
	request.Header.Set("Idempotency-Key", "20000000-0000-4000-8000-000000000002")
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusConflict {
		t.Fatalf("conflict status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestContactAdministrationRequiresPermissionAndCSRF(t *testing.T) {
	accountID, messageID := uuid.NewString(), uuid.NewString()
	principal := identity.Principal{ID: accountID, Verified: true, ExpiresAt: time.Now().Add(time.Hour), Permissions: []string{"admin_contacts_lists", "admin_contacts_reply", "admin_contacts_delete"}}
	auth := identity.NewMiddleware(contactAuthenticatorStub{principal: principal}, "session", "csrf")
	admin := &adminRepositoryStub{page: AdminPage{Items: []AdminMessage{}, Page: PageMetadata{CurrentPage: 1, LastPage: 1, PerPage: 20}}, item: AdminMessage{PublicID: messageID, Status: "pending"}}
	handler := &Handler{repository: &repositoryStub{}, admin: admin, limiter: &limiterStub{allowed: true}, auth: auth, logger: slog.New(slog.NewTextHandler(io.Discard, nil)), pepper: []byte("test-contact-pepper-at-least-32-bytes"), webOrigin: "http://localhost:3000", now: time.Now}
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/admin/contact-messages", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous status=%d body=%s", response.Code, response.Body.String())
	}

	request := httptest.NewRequest(http.MethodGet, "/api/v3/admin/contact-messages", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("list status=%d cache=%q body=%s", response.Code, response.Header().Get("Cache-Control"), response.Body.String())
	}

	request = httptest.NewRequest(http.MethodPost, "/api/v3/admin/contact-messages/"+messageID+"/reply", strings.NewReader(`{"reply":"Merci pour votre message."}`))
	request.Header.Set("Idempotency-Key", uuid.NewString())
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("missing csrf status=%d body=%s", response.Code, response.Body.String())
	}

	request = httptest.NewRequest(http.MethodPost, "/api/v3/admin/contact-messages/"+messageID+"/reply", strings.NewReader(`{"reply":"Merci pour votre message."}`))
	request.Header.Set("Idempotency-Key", uuid.NewString())
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	request.Header.Set("X-CSRF-Token", "csrf-token")
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusAccepted || admin.reply.ActorID != accountID || admin.reply.MessageID != messageID || admin.reply.RequestHash == "" {
		t.Fatalf("reply status=%d command=%#v body=%s", response.Code, admin.reply, response.Body.String())
	}
}
