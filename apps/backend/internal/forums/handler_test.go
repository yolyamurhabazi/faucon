package forums

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type repositoryStub struct {
	home   Home
	page   TopicPage
	detail TopicDetail
	query  TopicQuery
	err    error
}

func (repository *repositoryStub) Home(context.Context, string, string) (Home, error) {
	return repository.home, repository.err
}
func (repository *repositoryStub) ListTopics(_ context.Context, query TopicQuery) (TopicPage, error) {
	repository.query = query
	return repository.page, repository.err
}
func (repository *repositoryStub) FindTopic(context.Context, string, string, string, string, int, int) (TopicDetail, error) {
	return repository.detail, repository.err
}
func (repository *repositoryStub) CreateTopic(context.Context, CreateTopicCommand) (Topic, bool, error) {
	return Topic{}, false, repository.err
}
func (repository *repositoryStub) AddPost(context.Context, AddPostCommand) (Post, int, bool, error) {
	return Post{}, 0, false, repository.err
}
func (repository *repositoryStub) ToggleTopicLike(context.Context, string, string) (ActionResult, error) {
	return ActionResult{}, repository.err
}
func (repository *repositoryStub) ToggleTopicBookmark(context.Context, string, string) (ActionResult, error) {
	return ActionResult{}, repository.err
}
func (repository *repositoryStub) TogglePostLike(context.Context, string, string) (ActionResult, error) {
	return ActionResult{}, repository.err
}

func testHandler(repository Repository) http.Handler {
	mux := http.NewServeMux()
	NewHandler(repository, nil, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	return mux
}

func TestForumSearchForwardsFilters(t *testing.T) {
	repository := &repositoryStub{page: TopicPage{Items: []Topic{}, Page: PageMeta{CurrentPage: 2, LastPage: 4}}}
	request := httptest.NewRequest(http.MethodGet, "/api/v3/forums/search?search=impact&sort=popular&page=2&per_page=6", nil)
	response := httptest.NewRecorder()
	testHandler(repository).ServeHTTP(response, request)
	if response.Code != http.StatusOK || repository.query.Search != "impact" || repository.query.Sort != "popular" || repository.query.Page != 2 || repository.query.PerPage != 6 {
		t.Fatalf("status=%d query=%#v body=%s", response.Code, repository.query, response.Body.String())
	}
}

func TestForumTopicNotFoundAndValidation(t *testing.T) {
	response := httptest.NewRecorder()
	testHandler(&repositoryStub{err: ErrTopicNotFound}).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/forums/general/topics/missing/posts", nil))
	if response.Code != http.StatusNotFound || !strings.Contains(response.Body.String(), `"topic_not_found"`) {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	invalid := httptest.NewRecorder()
	testHandler(&repositoryStub{}).ServeHTTP(invalid, httptest.NewRequest(http.MethodPost, "/api/v3/forums/topics", strings.NewReader(`{"forum_public_id":"general","title":"x","description":"y"}`)))
	if invalid.Code != http.StatusUnprocessableEntity || !strings.Contains(invalid.Body.String(), `"idempotency_key_required"`) {
		t.Fatalf("status=%d body=%s", invalid.Code, invalid.Body.String())
	}
}

func TestForumErrorsDoNotLeak(t *testing.T) {
	response := httptest.NewRecorder()
	testHandler(&repositoryStub{err: errors.New("database secret")}).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/forums", nil))
	if response.Code != http.StatusInternalServerError || strings.Contains(response.Body.String(), "database secret") {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}
