package events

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
	event      Event
	categories []Category
	query      Query
	err        error
}

func (repository *repositoryStub) List(_ context.Context, query Query) (Page, error) {
	repository.query = query
	return repository.page, repository.err
}
func (repository *repositoryStub) Find(_ context.Context, _, _, _ string) (Event, error) {
	return repository.event, repository.err
}
func (repository *repositoryStub) Categories(_ context.Context, _, _ string) ([]Category, error) {
	return repository.categories, repository.err
}
func (repository *repositoryStub) Report(_ context.Context, _ ReportCommand) (ReportResult, error) {
	return ReportResult{}, repository.err
}
func (repository *repositoryStub) AuthoringOptions(_ context.Context, _ string) (AuthoringOptions, error) {
	return AuthoringOptions{}, repository.err
}
func (repository *repositoryStub) ListManaged(_ context.Context, _ ManagedQuery) (ManagedPage, error) {
	return ManagedPage{}, repository.err
}
func (repository *repositoryStub) FindManaged(_ context.Context, _, _, _ string, _ bool) (ManagedEvent, error) {
	return ManagedEvent{}, repository.err
}
func (repository *repositoryStub) CreateManaged(_ context.Context, _ ManagedCommand) (ManagedMutation, error) {
	return ManagedMutation{}, repository.err
}
func (repository *repositoryStub) UpdateManaged(_ context.Context, _ ManagedCommand) (ManagedMutation, error) {
	return ManagedMutation{}, repository.err
}
func (repository *repositoryStub) SubmitManaged(_ context.Context, _ ManagedCommand) (ManagedMutation, error) {
	return ManagedMutation{}, repository.err
}
func (repository *repositoryStub) ListModeration(_ context.Context, _ ModerationQuery) (ModerationPage, error) {
	return ModerationPage{}, repository.err
}
func (repository *repositoryStub) Moderate(_ context.Context, _ ModerationCommand) (ManagedMutation, error) {
	return ManagedMutation{}, repository.err
}

func testHandler(repository Repository) http.Handler {
	mux := http.NewServeMux()
	NewHandler(repository, nil, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	return mux
}

func TestEventListForwardsFilters(t *testing.T) {
	repository := &repositoryStub{page: Page{Items: []Event{}, Page: PageMeta{CurrentPage: 2, LastPage: 3}}}
	request := httptest.NewRequest(http.MethodGet, "/api/v3/events?search=emploi&type=in_person&timing=upcoming&category=carriere&sort=popular&page=2&per_page=6", nil)
	response := httptest.NewRecorder()
	testHandler(repository).ServeHTTP(response, request)
	if response.Code != http.StatusOK || repository.query.Search != "emploi" || repository.query.Type != "in_person" || repository.query.Timing != "upcoming" || repository.query.Category != "carriere" || repository.query.Sort != "popular" || repository.query.Page != 2 || repository.query.PerPage != 6 {
		t.Fatalf("status=%d query=%#v body=%s", response.Code, repository.query, response.Body.String())
	}
}

func TestEventDetailNotFound(t *testing.T) {
	for _, target := range []string{"/api/v3/events/not%20safe", "/api/v3/events/missing"} {
		response := httptest.NewRecorder()
		testHandler(&repositoryStub{err: ErrNotFound}).ServeHTTP(response, httptest.NewRequest(http.MethodGet, target, nil))
		if response.Code != http.StatusNotFound || !strings.Contains(response.Body.String(), `"event_not_found"`) {
			t.Fatalf("target=%s status=%d body=%s", target, response.Code, response.Body.String())
		}
	}
}

func TestEventErrorsDoNotLeak(t *testing.T) {
	response := httptest.NewRecorder()
	testHandler(&repositoryStub{err: errors.New("database secret")}).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/events", nil))
	if response.Code != http.StatusInternalServerError || strings.Contains(response.Body.String(), "database secret") {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}
