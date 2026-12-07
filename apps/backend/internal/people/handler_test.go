package people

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
	person     Person
	query      Query
	identifier string
	err        error
}

func (repository *repositoryStub) List(_ context.Context, query Query) (Page, error) {
	repository.query = query
	return repository.page, repository.err
}

func (repository *repositoryStub) Find(_ context.Context, identifier, _, _ string) (Person, error) {
	repository.identifier = identifier
	return repository.person, repository.err
}

func testHandler(repository Repository) http.Handler {
	mux := http.NewServeMux()
	NewHandler(repository, nil, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	return mux
}

func TestInstructorListUsesSafeFilters(t *testing.T) {
	repository := &repositoryStub{page: Page{Items: []Person{{PublicID: "id", DisplayName: "Teacher", Role: "teacher"}}, Page: PageMeta{Total: 1}}}
	request := httptest.NewRequest(http.MethodGet, "/api/v3/instructors?search=python&category=development&country=9&province=11&city=12&district=13&meeting_type=online&population=group&day=monday&min_time=08:30&max_time=17:45&verified=1&with_courses=true&sort=title&page=2&per_page=9", nil)
	response := httptest.NewRecorder()
	testHandler(repository).ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"pagination"`) {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	if repository.query.Role != "teacher" || repository.query.Search != "python" || !repository.query.Verified || !repository.query.WithCourses || repository.query.Sort != "title" || repository.query.Page != 2 || repository.query.PerPage != 9 {
		t.Fatalf("query=%#v", repository.query)
	}
	if repository.query.Category != "development" || repository.query.Country != "9" || repository.query.Province != "11" || repository.query.City != "12" || repository.query.District != "13" {
		t.Fatalf("directory filters=%#v", repository.query)
	}
	if repository.query.MeetingType != "online" || repository.query.Population != "group" || repository.query.Day != "monday" || repository.query.MinTime != "08:30" || repository.query.MaxTime != "17:45" {
		t.Fatalf("availability filters=%#v", repository.query)
	}
}

func TestInstructorListDropsInvalidAvailabilityFilters(t *testing.T) {
	repository := &repositoryStub{page: Page{Items: []Person{}, Page: PageMeta{CurrentPage: 1, LastPage: 1}}}
	response := httptest.NewRecorder()
	testHandler(repository).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/instructors?meeting_type=unsafe&population=other&day=funday&min_time=99:99&max_time=script", nil))
	if response.Code != http.StatusOK || repository.query.MeetingType != "" || repository.query.Population != "" || repository.query.Day != "" || repository.query.MinTime != "" || repository.query.MaxTime != "" {
		t.Fatalf("status=%d query=%#v", response.Code, repository.query)
	}
}

func TestOrganizationListSelectsOrganizationRole(t *testing.T) {
	repository := &repositoryStub{page: Page{Items: []Person{}, Page: PageMeta{CurrentPage: 1, LastPage: 1}}}
	response := httptest.NewRecorder()
	testHandler(repository).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/organizations", nil))
	if response.Code != http.StatusOK || repository.query.Role != "organization" {
		t.Fatalf("status=%d role=%s body=%s", response.Code, repository.query.Role, response.Body.String())
	}
}

func TestPersonRejectsInvalidIdentifierAndHidesMissing(t *testing.T) {
	for _, target := range []string{"/api/v3/people/not%20safe", "/api/v3/people/missing"} {
		repository := &repositoryStub{err: ErrNotFound}
		response := httptest.NewRecorder()
		testHandler(repository).ServeHTTP(response, httptest.NewRequest(http.MethodGet, target, nil))
		if response.Code != http.StatusNotFound || !strings.Contains(response.Body.String(), `"person_not_found"`) {
			t.Fatalf("target=%s status=%d body=%s", target, response.Code, response.Body.String())
		}
	}
}

func TestPeopleInternalErrorsDoNotLeak(t *testing.T) {
	response := httptest.NewRecorder()
	testHandler(&repositoryStub{err: errors.New("database secret")}).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/instructors", nil))
	if response.Code != http.StatusInternalServerError || strings.Contains(response.Body.String(), "database secret") {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}
