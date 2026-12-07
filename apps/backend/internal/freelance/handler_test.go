package freelance

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

type repositoryStub struct {
	workspace Workspace
	mission   MissionCommand
	proposal  ProposalCommand
	result    MutationResult
	err       error
}

func (stub *repositoryStub) Workspace(context.Context, string, int, int) (Workspace, error) {
	return stub.workspace, stub.err
}
func (stub *repositoryStub) CreateMission(_ context.Context, command MissionCommand) (MutationResult, error) {
	stub.mission = command
	return stub.result, stub.err
}
func (stub *repositoryStub) CreateService(context.Context, ServiceCommand) (MutationResult, error) {
	return stub.result, stub.err
}
func (stub *repositoryStub) UpsertProposal(_ context.Context, command ProposalCommand) (MutationResult, error) {
	stub.proposal = command
	return stub.result, stub.err
}
func (stub *repositoryStub) AcceptProposal(context.Context, ResourceCommand) (MutationResult, error) {
	return stub.result, stub.err
}
func (stub *repositoryStub) AcceptContract(context.Context, ResourceCommand) (MutationResult, error) {
	return stub.result, stub.err
}
func (stub *repositoryStub) CreateMilestone(context.Context, MilestoneCommand) (MutationResult, error) {
	return stub.result, stub.err
}
func (stub *repositoryStub) SubmitMilestone(context.Context, SubmitCommand) (MutationResult, error) {
	return stub.result, stub.err
}
func (stub *repositoryStub) ReviewMilestone(context.Context, ReviewCommand) (MutationResult, error) {
	return stub.result, stub.err
}

type authenticatorStub struct{ principal identity.Principal }

func (stub authenticatorStub) Authenticate(context.Context, string) (identity.Principal, string, error) {
	return stub.principal, "session", nil
}
func (stub authenticatorStub) AuthenticateMutation(context.Context, string, string) (identity.Principal, error) {
	return stub.principal, nil
}

func TestFreelanceRoutesRequireSessionCSRFAndSpecificPermission(t *testing.T) {
	accountID, key := uuid.NewString(), uuid.NewString()
	permissions := []string{workspacePermission, missionsPermission, servicesPermission, proposalsPermission, contractsPermission}
	principal := identity.Principal{ID: accountID, Verified: true, ExpiresAt: time.Now().Add(time.Hour), Permissions: permissions}
	repository := &repositoryStub{workspace: Workspace{Missions: []Mission{}}, result: MutationResult{Kind: "mission", PublicID: uuid.NewString()}}
	auth := identity.NewMiddleware(authenticatorStub{principal: principal}, "session", "csrf")
	mux := http.NewServeMux()
	NewHandler(repository, auth, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)

	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/me/freelance", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous status=%d", response.Code)
	}

	request := httptest.NewRequest(http.MethodGet, "/api/v3/me/freelance", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("workspace status=%d body=%s", response.Code, response.Body.String())
	}

	body := `{"title":" Mission QA ","description":"Livrables détaillés","budget_min_minor":1000,"budget_max_minor":2000,"currency":"usd","budget_type":"fixed","visibility":"public"}`
	request = httptest.NewRequest(http.MethodPost, "/api/v3/me/freelance/missions", strings.NewReader(body))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("missing csrf status=%d", response.Code)
	}

	request = httptest.NewRequest(http.MethodPost, "/api/v3/me/freelance/missions", strings.NewReader(body))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	request.Header.Set("X-CSRF-Token", "csrf-token")
	request.Header.Set("Idempotency-Key", key)
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusCreated || repository.mission.ActorID != accountID || repository.mission.Currency != "USD" || repository.mission.Title != "Mission QA" {
		t.Fatalf("create status=%d command=%#v body=%s", response.Code, repository.mission, response.Body.String())
	}

	principal.Permissions = []string{workspacePermission}
	auth = identity.NewMiddleware(authenticatorStub{principal: principal}, "session", "csrf")
	mux = http.NewServeMux()
	NewHandler(repository, auth, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	request = httptest.NewRequest(http.MethodPost, "/api/v3/me/freelance/missions", strings.NewReader(body))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	request.Header.Set("X-CSRF-Token", "csrf-token")
	request.Header.Set("Idempotency-Key", uuid.NewString())
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("specific permission status=%d", response.Code)
	}
}

func TestFreelanceValidationRejectsUnsafeCoverAndSelfProposalErrorsAreHidden(t *testing.T) {
	principal := identity.Principal{ID: uuid.NewString(), Verified: true, ExpiresAt: time.Now().Add(time.Hour), Permissions: []string{workspacePermission, servicesPermission, proposalsPermission}}
	repository := &repositoryStub{result: MutationResult{Kind: "service", PublicID: uuid.NewString()}}
	auth := identity.NewMiddleware(authenticatorStub{principal: principal}, "session", "csrf")
	mux := http.NewServeMux()
	NewHandler(repository, auth, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	request := httptest.NewRequest(http.MethodPost, "/api/v3/me/freelance/services", strings.NewReader(`{"title":"Service","description":"Détails","cover_path":"javascript:alert(1)","tier":"basic","package_title":"Pack","price_minor":100,"currency":"USD","delivery_days":2,"revisions":1}`))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	request.Header.Set("X-CSRF-Token", "csrf-token")
	request.Header.Set("Idempotency-Key", uuid.NewString())
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unsafe cover status=%d body=%s", response.Code, response.Body.String())
	}

	repository.err = ErrForbidden
	missionID := uuid.NewString()
	request = httptest.NewRequest(http.MethodPost, "/api/v3/me/freelance/missions/"+missionID+"/proposals", strings.NewReader(`{"amount_minor":100,"delivery_days":2,"cover_letter":"Bonjour"}`))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	request.Header.Set("X-CSRF-Token", "csrf-token")
	request.Header.Set("Idempotency-Key", uuid.NewString())
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden || strings.Contains(response.Body.String(), "database") {
		t.Fatalf("forbidden status=%d body=%s", response.Code, response.Body.String())
	}
}
