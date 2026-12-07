package learning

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
	page       CatalogPage
	course     Course
	categories []Category
	err        error
	query      CatalogQuery
}

func (stub *repositoryStub) List(_ context.Context, query CatalogQuery) (CatalogPage, error) {
	stub.query = query
	return stub.page, stub.err
}

func (stub *repositoryStub) FindPublic(context.Context, string, string) (Course, error) {
	return stub.course, stub.err
}

func (stub *repositoryStub) Categories(context.Context, string) ([]Category, error) {
	return stub.categories, stub.err
}

func testHandler(repository Repository) *Handler {
	return NewHandler(repository, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestListReturnsStableEnvelopeAndFilters(t *testing.T) {
	repository := &repositoryStub{page: CatalogPage{Items: []Course{}, Page: PageMetadata{CurrentPage: 2, LastPage: 2, PerPage: 12, Total: 13}}}
	mux := http.NewServeMux()
	testHandler(repository).RegisterRoutes(mux)
	request := httptest.NewRequest(http.MethodGet, "/api/v3/courses?search=python&category=digital-skills&pricing=free&page=2", nil)
	request.Header.Set("Accept-Language", "fr-FR,fr;q=0.9")
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"api_version":"v3"`) {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	if repository.query.Search != "python" || repository.query.Category != "digital-skills" || repository.query.Pricing != "free" || repository.query.Page != 2 || repository.query.Locale != "fr-fr" {
		t.Fatalf("query = %#v", repository.query)
	}
}

func TestShowDoesNotExposeMissingCourse(t *testing.T) {
	mux := http.NewServeMux()
	testHandler(&repositoryStub{err: ErrNotFound}).RegisterRoutes(mux)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/courses/private-course", nil))
	if response.Code != http.StatusNotFound || !strings.Contains(response.Body.String(), `"code":"not_found"`) {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestHandlerUsesGenericServerError(t *testing.T) {
	mux := http.NewServeMux()
	testHandler(&repositoryStub{err: errors.New("database details")}).RegisterRoutes(mux)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/courses", nil))
	if response.Code != http.StatusInternalServerError || strings.Contains(response.Body.String(), "database details") {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}
