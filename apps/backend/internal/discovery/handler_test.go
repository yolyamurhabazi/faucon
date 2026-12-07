package discovery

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
	page  Page
	query Query
	err   error
}

func (repository *repositoryStub) Search(_ context.Context, query Query) (Page, error) {
	repository.query = query
	return repository.page, repository.err
}

func testHandler(repository Repository) http.Handler {
	mux := http.NewServeMux()
	NewHandler(repository, nil, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	return mux
}

func TestSearchReturnsGroupedStableEnvelope(t *testing.T) {
	repository := &repositoryStub{page: Page{Query: "python", Total: 1, Groups: []Group{{Type: "courses", Count: 1, Items: []Result{{PublicID: "id", Type: "courses", Title: "Python"}}}}}}
	request := httptest.NewRequest(http.MethodGet, "/api/v3/search?q=python&type=courses&per_type=7", nil)
	request.Header.Set("Accept-Language", "fr-FR,fr;q=0.9")
	response := httptest.NewRecorder()
	testHandler(repository).ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"api_version":"v3"`) || !strings.Contains(response.Body.String(), `"groups"`) {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	if repository.query.Search != "python" || repository.query.Type != "courses" || repository.query.PerType != 7 || repository.query.Locale != "fr-fr" {
		t.Fatalf("query=%#v", repository.query)
	}
}

func TestSearchRejectsShortOrUnsupportedQueries(t *testing.T) {
	for _, target := range []string{"/api/v3/search?q=x", "/api/v3/search?q=python&type=private"} {
		response := httptest.NewRecorder()
		testHandler(&repositoryStub{}).ServeHTTP(response, httptest.NewRequest(http.MethodGet, target, nil))
		if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"validation_error"`) {
			t.Fatalf("target=%s status=%d body=%s", target, response.Code, response.Body.String())
		}
	}
}

func TestEmptySearchDoesNotFail(t *testing.T) {
	repository := &repositoryStub{page: Page{Groups: []Group{}}}
	response := httptest.NewRecorder()
	testHandler(repository).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/search", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestSearchHidesInternalErrors(t *testing.T) {
	response := httptest.NewRecorder()
	testHandler(&repositoryStub{err: errors.New("database secret")}).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/search?q=python", nil))
	if response.Code != http.StatusInternalServerError || strings.Contains(response.Body.String(), "database secret") {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}
