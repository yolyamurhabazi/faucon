package research

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

type repositoryStub struct {
	listQuery CatalogQuery
	listPage  CatalogPage
	record    Record
	author    Contributor
	subjects  []Subject
	err       error
}

func (stub *repositoryStub) List(_ context.Context, query CatalogQuery) (CatalogPage, error) {
	stub.listQuery = query
	return stub.listPage, stub.err
}

func (stub *repositoryStub) FindPublic(_ context.Context, _ string, _ string) (Record, error) {
	return stub.record, stub.err
}

func (stub *repositoryStub) FindAuthor(_ context.Context, _ string) (Contributor, error) {
	return stub.author, stub.err
}

func (stub *repositoryStub) Subjects(_ context.Context, _ string) ([]Subject, error) {
	return stub.subjects, stub.err
}

func TestListResearchParsesFiltersAndReturnsPagination(t *testing.T) {
	repository := &repositoryStub{listPage: CatalogPage{
		Items: []Record{{PublicID: "38b25839-9209-47af-a34f-ecfc0f25ea87", Title: "Research"}},
		Page:  PageMeta{CurrentPage: 2, PerPage: 12, Total: 13, LastPage: 2},
	}}
	handler := NewHandler(repository, slog.New(slog.NewTextHandler(io.Discard, nil)))
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	request := httptest.NewRequest(http.MethodGet,
		"/api/v3/research?search=analytics&type=journal_article&subject=education&page=2&per_page=12&year_from=2020&locale=fr",
		nil,
	)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", response.Code)
	}
	if repository.listQuery.Search != "analytics" || repository.listQuery.Subject != "education" {
		t.Fatalf("unexpected filters: %#v", repository.listQuery)
	}
	if repository.listQuery.Page != 2 || repository.listQuery.PerPage != 12 || repository.listQuery.YearFrom != 2020 {
		t.Fatalf("unexpected pagination: %#v", repository.listQuery)
	}
	var payload apiEnvelope
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !payload.Success {
		t.Fatal("expected a successful response")
	}
}

func TestShowResearchRejectsInvalidPublicID(t *testing.T) {
	handler := NewHandler(&repositoryStub{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)
	request := httptest.NewRequest(http.MethodGet, "/api/v3/research/not-a-uuid", nil)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d", response.Code)
	}
}

func TestShowResearchHidesMissingPublication(t *testing.T) {
	handler := NewHandler(&repositoryStub{err: ErrNotFound}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)
	request := httptest.NewRequest(http.MethodGet, "/api/v3/research/38b25839-9209-47af-a34f-ecfc0f25ea87", nil)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d", response.Code)
	}
}

func TestListResearchDoesNotLeakRepositoryErrors(t *testing.T) {
	handler := NewHandler(&repositoryStub{err: errors.New("database secret")}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)
	request := httptest.NewRequest(http.MethodGet, "/api/v3/research", nil)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d", response.Code)
	}
	if string(response.Body.Bytes()) == "database secret" {
		t.Fatal("repository error leaked to the client")
	}
}

func TestShowResearchAuthorUsesStableIdentityAndPagination(t *testing.T) {
	repository := &repositoryStub{
		author: Contributor{PublicID: "48b25839-9209-47af-a34f-ecfc0f25ea87", DisplayName: "Amina Diallo", ORCID: "0000-0002-1825-0097"},
		listPage: CatalogPage{
			Items: []Record{{PublicID: "58b25839-9209-47af-a34f-ecfc0f25ea87", Title: "Recherche ouverte"}},
			Page:  PageMeta{CurrentPage: 2, PerPage: 12, Total: 13, LastPage: 2},
		},
	}
	handler := NewHandler(repository, slog.New(slog.NewTextHandler(io.Discard, nil)))
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)
	request := httptest.NewRequest(http.MethodGet, "/api/v3/research/authors/48b25839-9209-47af-a34f-ecfc0f25ea87?page=2&per_page=12&locale=fr", nil)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", response.Code)
	}
	if repository.listQuery.Author != repository.author.ORCID || repository.listQuery.Page != 2 || repository.listQuery.PerPage != 12 {
		t.Fatalf("unexpected author query: %#v", repository.listQuery)
	}
	var payload struct {
		Success bool          `json:"success"`
		Data    AuthorCatalog `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !payload.Success || payload.Data.Contributor.PublicID != repository.author.PublicID || len(payload.Data.Items) != 1 {
		t.Fatalf("unexpected author payload: %#v", payload)
	}
}
