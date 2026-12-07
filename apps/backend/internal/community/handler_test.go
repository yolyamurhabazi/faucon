package community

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
	page       Page
	post       Post
	categories []Category
	query      Query
	err        error
}

func (repository *repositoryStub) List(_ context.Context, query Query) (Page, error) {
	repository.query = query
	return repository.page, repository.err
}
func (repository *repositoryStub) Find(_ context.Context, _, _, _ string) (Post, error) {
	return repository.post, repository.err
}
func (repository *repositoryStub) Categories(_ context.Context, _, _ string) ([]Category, error) {
	return repository.categories, repository.err
}

func testHandler(repository Repository) http.Handler {
	mux := http.NewServeMux()
	NewHandler(repository, nil, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	return mux
}

func TestBlogListForwardsFilters(t *testing.T) {
	repository := &repositoryStub{page: Page{Items: []Post{}, Page: PageMeta{CurrentPage: 2, LastPage: 3}}}
	request := httptest.NewRequest(http.MethodGet, "/api/v3/blog?search=impact&category=innovation&author=aubin&sort=popular&page=2&per_page=6", nil)
	response := httptest.NewRecorder()
	testHandler(repository).ServeHTTP(response, request)
	if response.Code != http.StatusOK || repository.query.Search != "impact" || repository.query.Category != "innovation" || repository.query.Author != "aubin" || repository.query.Sort != "popular" || repository.query.Page != 2 || repository.query.PerPage != 6 {
		t.Fatalf("status=%d query=%#v body=%s", response.Code, repository.query, response.Body.String())
	}
}

func TestBlogDetailNotFound(t *testing.T) {
	for _, target := range []string{"/api/v3/blog/not%20safe", "/api/v3/blog/missing"} {
		response := httptest.NewRecorder()
		testHandler(&repositoryStub{err: ErrNotFound}).ServeHTTP(response, httptest.NewRequest(http.MethodGet, target, nil))
		if response.Code != http.StatusNotFound || !strings.Contains(response.Body.String(), `"blog_post_not_found"`) {
			t.Fatalf("target=%s status=%d body=%s", target, response.Code, response.Body.String())
		}
	}
}

func TestBlogErrorsDoNotLeak(t *testing.T) {
	response := httptest.NewRecorder()
	testHandler(&repositoryStub{err: errors.New("database secret")}).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/blog", nil))
	if response.Code != http.StatusInternalServerError || strings.Contains(response.Body.String(), "database secret") {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}
