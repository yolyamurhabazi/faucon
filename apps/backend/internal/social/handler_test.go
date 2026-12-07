package social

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
	feed          Feed
	created       Post
	createCommand CreatePostCommand
	err           error
}

func (stub *repositoryStub) Feed(context.Context, FeedQuery) (Feed, error) {
	return stub.feed, stub.err
}
func (stub *repositoryStub) FindPost(context.Context, string, string) (Post, error) {
	return Post{}, stub.err
}
func (stub *repositoryStub) Events(context.Context, string, int64, int) ([]Event, int64, error) {
	return []Event{}, 0, stub.err
}
func (stub *repositoryStub) CreatePost(_ context.Context, command CreatePostCommand) (Post, bool, error) {
	stub.createCommand = command
	return stub.created, false, stub.err
}
func (stub *repositoryStub) TogglePostReaction(context.Context, string, string, string) (ActionResult, error) {
	return ActionResult{}, stub.err
}
func (stub *repositoryStub) ToggleCommentReaction(context.Context, string, string, string) (ActionResult, error) {
	return ActionResult{}, stub.err
}
func (stub *repositoryStub) ToggleBookmark(context.Context, string, string) (ActionResult, error) {
	return ActionResult{}, stub.err
}
func (stub *repositoryStub) AddComment(context.Context, AddCommentCommand) (Comment, int64, bool, error) {
	return Comment{}, 0, false, stub.err
}
func (stub *repositoryStub) RecordShare(context.Context, ShareCommand) (ActionResult, bool, error) {
	return ActionResult{}, false, stub.err
}
func (stub *repositoryStub) ResolveMedia(context.Context, string, string) (MediaFile, error) {
	return MediaFile{}, stub.err
}
func (stub *repositoryStub) ResolveStoryMedia(context.Context, string, string) (MediaFile, error) {
	return MediaFile{}, stub.err
}

type authenticatorStub struct{ principal identity.Principal }

func (stub authenticatorStub) Authenticate(context.Context, string) (identity.Principal, string, error) {
	return stub.principal, "session", nil
}
func (stub authenticatorStub) AuthenticateMutation(context.Context, string, string) (identity.Principal, error) {
	return stub.principal, nil
}

func TestSocialFeedIsPublicAndMutationsRequireCSRFAndPermission(t *testing.T) {
	accountID, postID, key := uuid.NewString(), uuid.NewString(), uuid.NewString()
	principal := identity.Principal{ID: accountID, Verified: true, ExpiresAt: time.Now().Add(time.Hour), Permissions: []string{socialPermission}}
	repository := &repositoryStub{feed: Feed{Tab: "latest", Posts: []Post{}, Stories: []Story{}}, created: Post{PublicID: postID, Media: []Media{}, Comments: []Comment{}}}
	auth := identity.NewMiddleware(authenticatorStub{principal: principal}, "session", "csrf")
	mux := http.NewServeMux()
	NewHandler(repository, auth, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)

	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/social/feed?tab=latest", nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"authenticated":false`) {
		t.Fatalf("anonymous feed status=%d body=%s", response.Code, response.Body.String())
	}

	request := httptest.NewRequest(http.MethodPost, "/api/v3/social/posts", strings.NewReader(`{"body":"Une publication","language":"fr","visibility":"public"}`))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("missing csrf status=%d body=%s", response.Code, response.Body.String())
	}

	request = httptest.NewRequest(http.MethodPost, "/api/v3/social/posts", strings.NewReader(`{"body":" Une publication ","language":"fr-FR","visibility":"public"}`))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	request.Header.Set("X-CSRF-Token", "csrf-token")
	request.Header.Set("Idempotency-Key", key)
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusCreated || repository.createCommand.AuthorID != accountID || repository.createCommand.Body != "Une publication" || repository.createCommand.Language != "fr" || repository.createCommand.IdempotencyKey != key {
		t.Fatalf("create status=%d command=%#v body=%s", response.Code, repository.createCommand, response.Body.String())
	}
}

func TestSocialMutationRejectsMissingPermission(t *testing.T) {
	principal := identity.Principal{ID: uuid.NewString(), Verified: true, ExpiresAt: time.Now().Add(time.Hour)}
	auth := identity.NewMiddleware(authenticatorStub{principal: principal}, "session", "csrf")
	mux := http.NewServeMux()
	NewHandler(&repositoryStub{}, auth, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	request := httptest.NewRequest(http.MethodPost, "/api/v3/social/posts", strings.NewReader(`{"body":"Publication","language":"fr","visibility":"public"}`))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	request.Header.Set("X-CSRF-Token", "csrf-token")
	request.Header.Set("Idempotency-Key", uuid.NewString())
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("missing permission status=%d body=%s", response.Code, response.Body.String())
	}
}
