package ecosystem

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
	projectQuery ProjectQuery
	startupQuery StartupQuery
	projectPage  ProjectPage
	startupPage  StartupPage
	project      Project
	startup      Startup
	err          error
}

func (stub *repositoryStub) ListProjects(_ context.Context, query ProjectQuery) (ProjectPage, error) {
	stub.projectQuery = query
	return stub.projectPage, stub.err
}
func (stub *repositoryStub) FindProject(context.Context, string, string) (Project, error) {
	return stub.project, stub.err
}
func (stub *repositoryStub) ListStartups(_ context.Context, query StartupQuery) (StartupPage, error) {
	stub.startupQuery = query
	return stub.startupPage, stub.err
}
func (stub *repositoryStub) FindStartup(context.Context, string, string) (Startup, error) {
	return stub.startup, stub.err
}

func TestProjectAndStartupRoutesParseFilters(t *testing.T) {
	stub := &repositoryStub{projectPage: ProjectPage{Items: []Project{}}, startupPage: StartupPage{Items: []Startup{}}}
	mux := http.NewServeMux()
	NewHandler(stub, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)

	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/projects?search=python&skill=python&origin=freelance&collaborators=true&page=2&sort=title", nil))
	if response.Code != http.StatusOK || stub.projectQuery.Search != "python" || stub.projectQuery.Skill != "python" || stub.projectQuery.Origin != "freelance" || !stub.projectQuery.Collaborators || stub.projectQuery.Page != 2 || stub.projectQuery.Sort != "title" {
		t.Fatalf("unexpected project query %#v status=%d", stub.projectQuery, response.Code)
	}

	response = httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/startups?search=learning&sector=EdTech&stage=mvp&country=za&sort=title", nil))
	if response.Code != http.StatusOK || stub.startupQuery.Search != "learning" || stub.startupQuery.Sector != "EdTech" || stub.startupQuery.Stage != "mvp" || stub.startupQuery.Country != "za" || stub.startupQuery.Sort != "title" {
		t.Fatalf("unexpected startup query %#v status=%d", stub.startupQuery, response.Code)
	}
}

func TestEcosystemRoutesHideInvalidAndMissingIdentifiers(t *testing.T) {
	mux := http.NewServeMux()
	NewHandler(&repositoryStub{err: ErrNotFound}, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	for _, path := range []string{"/api/v3/projects/bad%20slug", "/api/v3/projects/missing", "/api/v3/startups/bad%20slug", "/api/v3/startups/missing"} {
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusNotFound {
			t.Fatalf("%s status=%d", path, response.Code)
		}
	}
}

func TestEcosystemHandlerDoesNotLeakRepositoryErrors(t *testing.T) {
	mux := http.NewServeMux()
	NewHandler(&repositoryStub{err: errors.New("database secret")}, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/projects", nil))
	if response.Code != http.StatusInternalServerError || response.Body.String() == "database secret" {
		t.Fatalf("unexpected error response %d %s", response.Code, response.Body.String())
	}
}
