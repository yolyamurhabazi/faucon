package bundles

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
	page   Page
	bundle Bundle
	query  Query
	err    error
}

func (repository *repositoryStub) List(_ context.Context, query Query) (Page, error) {
	repository.query = query
	return repository.page, repository.err
}
func (repository *repositoryStub) Find(_ context.Context, _, _, _ string) (Bundle, error) {
	return repository.bundle, repository.err
}
func testHandler(repository Repository) http.Handler {
	mux := http.NewServeMux()
	NewHandler(repository, nil, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	return mux
}

func TestBundleListForwardsFilters(t *testing.T) {
	repository := &repositoryStub{page: Page{Items: []Bundle{}, Page: PageMeta{CurrentPage: 2, LastPage: 2}}}
	request := httptest.NewRequest(http.MethodGet, "/api/v3/bundles?search=python&category=dev&pricing=paid&certificate=1&sort=price_asc&page=2&per_page=9", nil)
	response := httptest.NewRecorder()
	testHandler(repository).ServeHTTP(response, request)
	if response.Code != http.StatusOK || repository.query.Search != "python" || repository.query.Category != "dev" || repository.query.Pricing != "paid" || !repository.query.Certificate || repository.query.Sort != "price_asc" || repository.query.Page != 2 || repository.query.PerPage != 9 {
		t.Fatalf("status=%d query=%#v body=%s", response.Code, repository.query, response.Body.String())
	}
}

func TestBundleDetailNotFound(t *testing.T) {
	for _, target := range []string{"/api/v3/bundles/not%20safe", "/api/v3/bundles/missing"} {
		response := httptest.NewRecorder()
		testHandler(&repositoryStub{err: ErrNotFound}).ServeHTTP(response, httptest.NewRequest(http.MethodGet, target, nil))
		if response.Code != http.StatusNotFound || !strings.Contains(response.Body.String(), `"bundle_not_found"`) {
			t.Fatalf("target=%s status=%d body=%s", target, response.Code, response.Body.String())
		}
	}
}

func TestBundleErrorsDoNotLeak(t *testing.T) {
	response := httptest.NewRecorder()
	testHandler(&repositoryStub{err: errors.New("database secret")}).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/bundles", nil))
	if response.Code != http.StatusInternalServerError || strings.Contains(response.Body.String(), "database secret") {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}
