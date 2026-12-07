package research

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

type researchInteractionStub struct {
	repositoryStub
	viewerID       string
	comment        CommentMutation
	commentCommand CommentCommand
}

func (stub *researchInteractionStub) FindPublicForViewer(_ context.Context, _ string, _ string, viewerID string) (Record, error) {
	stub.viewerID = viewerID
	return stub.record, stub.err
}
func (stub *researchInteractionStub) ToggleRecordReaction(context.Context, InteractionCommand) (InteractionAction, error) {
	return InteractionAction{}, stub.err
}
func (stub *researchInteractionStub) ToggleCommentReaction(context.Context, InteractionCommand) (InteractionAction, error) {
	return InteractionAction{}, stub.err
}
func (stub *researchInteractionStub) ToggleBookmark(context.Context, InteractionCommand) (InteractionAction, error) {
	return InteractionAction{}, stub.err
}
func (stub *researchInteractionStub) CreateComment(_ context.Context, command CommentCommand) (CommentMutation, error) {
	stub.commentCommand = command
	return stub.comment, stub.err
}

func TestResearchDetailUsesOptionalViewerAndCommentRequiresVerifiedCSRF(t *testing.T) {
	accountID, recordID, commentID, key := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	principal := identity.Principal{ID: accountID, Verified: true, ExpiresAt: time.Now().Add(time.Hour)}
	repository := &researchInteractionStub{
		repositoryStub: repositoryStub{record: Record{PublicID: recordID, Title: "Publication", Comments: []Comment{}, Viewer: ViewerState{Authenticated: true}}},
		comment:        CommentMutation{Comment: Comment{PublicID: commentID, Body: "Question", Replies: []Comment{}}, Count: 1},
	}
	auth := identity.NewMiddleware(researchAuthenticatorStub{principal: principal}, "session", "csrf")
	mux := http.NewServeMux()
	NewHandler(repository, slog.New(slog.NewTextHandler(io.Discard, nil)), auth).RegisterRoutes(mux)

	request := httptest.NewRequest(http.MethodGet, "/api/v3/research/"+recordID, nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || repository.viewerID != accountID || !strings.Contains(response.Body.String(), `"authenticated":true`) {
		t.Fatalf("viewer detail status=%d viewer=%s body=%s", response.Code, repository.viewerID, response.Body.String())
	}

	request = httptest.NewRequest(http.MethodPost, "/api/v3/research/"+recordID+"/comments", strings.NewReader(`{"body":"Question"}`))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("missing csrf status=%d body=%s", response.Code, response.Body.String())
	}

	request = httptest.NewRequest(http.MethodPost, "/api/v3/research/"+recordID+"/comments", strings.NewReader(`{"body":"  Question  ","parent_public_id":""}`))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	request.Header.Set("X-CSRF-Token", "csrf-token")
	request.Header.Set("Idempotency-Key", key)
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusCreated || repository.commentCommand.ActorID != accountID || repository.commentCommand.RecordID != recordID || repository.commentCommand.Body != "Question" || repository.commentCommand.IdempotencyKey != key {
		t.Fatalf("comment status=%d command=%#v body=%s", response.Code, repository.commentCommand, response.Body.String())
	}
}

func TestResearchInteractionRejectsUnverifiedAccount(t *testing.T) {
	recordID := uuid.NewString()
	principal := identity.Principal{ID: uuid.NewString(), Verified: false, ExpiresAt: time.Now().Add(time.Hour)}
	repository := &researchInteractionStub{}
	auth := identity.NewMiddleware(researchAuthenticatorStub{principal: principal}, "session", "csrf")
	mux := http.NewServeMux()
	NewHandler(repository, slog.New(slog.NewTextHandler(io.Discard, nil)), auth).RegisterRoutes(mux)
	request := httptest.NewRequest(http.MethodPost, "/api/v3/research/"+recordID+"/bookmark", strings.NewReader(`{}`))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	request.Header.Set("X-CSRF-Token", "csrf-token")
	request.Header.Set("Idempotency-Key", uuid.NewString())
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "email_verification_required") {
		t.Fatalf("unverified status=%d body=%s", response.Code, response.Body.String())
	}
}
