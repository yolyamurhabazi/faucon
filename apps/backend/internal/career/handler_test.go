package career

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

type repositoryStub struct {
	query Query
	page  Page
	job   Job
	err   error
}

func (stub *repositoryStub) ListJobs(_ context.Context, query Query) (Page, error) {
	stub.query = query
	return stub.page, stub.err
}
func (stub *repositoryStub) FindJob(context.Context, string, string) (Job, error) {
	return stub.job, stub.err
}

func TestRoutesParseFiltersAndReturnJSON(t *testing.T) {
	stub := &repositoryStub{page: Page{Items: []Job{}}}
	mux := http.NewServeMux()
	NewHandler(stub, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/jobs?search=python&skill=python&category=Technology&work_arrangement=remote&payment_type=range&country=za&sort=salary&page=2&per_page=24", nil))
	if response.Code != http.StatusOK || stub.query.Search != "python" || stub.query.Skill != "python" || stub.query.Category != "Technology" || stub.query.WorkArrangement != "remote" || stub.query.PaymentType != "range" || stub.query.Country != "za" || stub.query.Sort != "salary" || stub.query.Page != 2 || stub.query.PerPage != 24 {
		t.Fatalf("unexpected query %#v status=%d", stub.query, response.Code)
	}
	if response.Header().Get("Content-Type") != "application/json; charset=utf-8" {
		t.Fatalf("content type=%q", response.Header().Get("Content-Type"))
	}
}

func TestRoutesHideInvalidAndMissingIdentifiers(t *testing.T) {
	mux := http.NewServeMux()
	NewHandler(&repositoryStub{err: ErrNotFound}, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	for _, path := range []string{"/api/v3/jobs/bad%20slug", "/api/v3/jobs/missing"} {
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusNotFound {
			t.Fatalf("%s status=%d", path, response.Code)
		}
	}
}

func TestHandlerDoesNotLeakRepositoryErrors(t *testing.T) {
	mux := http.NewServeMux()
	NewHandler(&repositoryStub{err: errors.New("database secret")}, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/jobs", nil))
	if response.Code != http.StatusInternalServerError || response.Body.String() == "database secret" {
		t.Fatalf("unexpected response %d %s", response.Code, response.Body.String())
	}
}
