package professional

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
	query   DirectoryQuery
	page    DirectoryPage
	profile Profile
	err     error
}

type credentialRepositoryStub struct {
	credential Credential
	err        error
}

func (stub *credentialRepositoryStub) FindCredential(_ context.Context, _, _ string) (Credential, error) {
	return stub.credential, stub.err
}

func (stub *repositoryStub) List(_ context.Context, query DirectoryQuery) (DirectoryPage, error) {
	stub.query = query
	return stub.page, stub.err
}

func (stub *repositoryStub) FindPublic(_ context.Context, _, _ string) (Profile, error) {
	return stub.profile, stub.err
}

func TestDirectoryRoutesParseFiltersAndSeparateFreelancers(t *testing.T) {
	repository := &repositoryStub{page: DirectoryPage{Items: []Profile{}, Page: PageMeta{CurrentPage: 2, PerPage: 12}}}
	mux := http.NewServeMux()
	NewHandler(repository, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)

	request := httptest.NewRequest(http.MethodGet, "/api/v3/freelancers?search=python&skill=python&location=Johannesburg&work_arrangement=remote&page=2&per_page=12&sort=title", nil)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("directory status=%d body=%s", response.Code, response.Body.String())
	}
	if !repository.query.FreelancersOnly || repository.query.Search != "python" || repository.query.Skill != "python" || repository.query.Page != 2 || repository.query.Sort != "title" {
		t.Fatalf("unexpected query %#v", repository.query)
	}
}

func TestProfileRouteHidesInvalidAndMissingIdentifiers(t *testing.T) {
	repository := &repositoryStub{err: ErrNotFound}
	mux := http.NewServeMux()
	NewHandler(repository, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	for _, path := range []string{"/api/v3/profiles/bad%20slug", "/api/v3/profiles/missing-profile"} {
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusNotFound {
			t.Fatalf("%s status=%d", path, response.Code)
		}
	}
}

func TestProfessionalHandlerDoesNotLeakRepositoryErrors(t *testing.T) {
	mux := http.NewServeMux()
	NewHandler(&repositoryStub{err: errors.New("database secret")}, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/profiles", nil))
	if response.Code != http.StatusInternalServerError || response.Body.String() == "database secret" {
		t.Fatalf("unexpected error response %d %s", response.Code, response.Body.String())
	}
}

func TestCredentialRouteValidatesPublicIdentifierAndReturnsProof(t *testing.T) {
	publicID := "78c5cc10-60bf-403e-9ca5-04ef015a940e"
	credentials := &credentialRepositoryStub{credential: Credential{ID: publicID, Verified: true}}
	mux := http.NewServeMux()
	NewHandler(&repositoryStub{}, slog.New(slog.NewTextHandler(io.Discard, nil))).EnableCredentials(credentials).RegisterRoutes(mux)

	invalid := httptest.NewRecorder()
	mux.ServeHTTP(invalid, httptest.NewRequest(http.MethodGet, "/api/v3/credentials/not-a-uuid", nil))
	if invalid.Code != http.StatusNotFound {
		t.Fatalf("invalid credential status=%d", invalid.Code)
	}

	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/credentials/"+publicID, nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"verified":true`) || !strings.Contains(response.Body.String(), publicID) {
		t.Fatalf("credential status=%d body=%s", response.Code, response.Body.String())
	}
}
