package impact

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
	workspace      Workspace
	goal           Goal
	createCommand  CreateGoalCommand
	stepCommand    StepUpdateCommand
	outcomeCommand OutcomeCommand
}

func (stub *repositoryStub) LoadWorkspace(context.Context, string, string, int, int) (Workspace, error) {
	return stub.workspace, nil
}
func (stub *repositoryStub) FindGoal(context.Context, string, string, string) (Goal, error) {
	return stub.goal, nil
}
func (stub *repositoryStub) CreateGoal(_ context.Context, command CreateGoalCommand) (MutationResult, error) {
	stub.createCommand = command
	return MutationResult{Goal: stub.goal}, nil
}
func (stub *repositoryStub) RegeneratePath(context.Context, string, string, string, string) (MutationResult, error) {
	return MutationResult{Goal: stub.goal}, nil
}
func (stub *repositoryStub) UpdateStep(_ context.Context, command StepUpdateCommand) (MutationResult, error) {
	stub.stepCommand = command
	return MutationResult{Goal: stub.goal}, nil
}
func (stub *repositoryStub) AddOutcome(_ context.Context, command OutcomeCommand) (MutationResult, error) {
	stub.outcomeCommand = command
	return MutationResult{Goal: stub.goal}, nil
}

type authenticatorStub struct{ principal identity.Principal }

func (stub authenticatorStub) Authenticate(context.Context, string) (identity.Principal, string, error) {
	return stub.principal, "session", nil
}
func (stub authenticatorStub) AuthenticateMutation(context.Context, string, string) (identity.Principal, error) {
	return stub.principal, nil
}

func TestImpactRoutesRequireSessionPermissionAndCSRF(t *testing.T) {
	accountID, goalID, skillID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	principal := identity.Principal{ID: accountID, Verified: true, ExpiresAt: time.Now().Add(time.Hour), Permissions: []string{impactPermission}}
	repository := &repositoryStub{workspace: Workspace{Goals: []GoalSummary{}, SkillCatalog: []SkillOption{}}, goal: Goal{GoalSummary: GoalSummary{PublicID: goalID, Title: "Objectif QA"}}}
	auth := identity.NewMiddleware(authenticatorStub{principal: principal}, "session", "csrf")
	mux := http.NewServeMux()
	NewHandler(repository, auth, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/me/impact/goals", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous status=%d", response.Code)
	}
	body := `{"goal_type":"career_job","title":"Objectif QA","target_country":"za","work_arrangement":"remote","preferred_language":"fr","strategy":"fastest","weekly_hours":8,"currency":"usd","skill_ids":["` + skillID + `"],"insights_enabled":true}`
	request := httptest.NewRequest(http.MethodPost, "/api/v3/me/impact/goals", strings.NewReader(body))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("missing csrf status=%d body=%s", response.Code, response.Body.String())
	}
	request = httptest.NewRequest(http.MethodPost, "/api/v3/me/impact/goals", strings.NewReader(body))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	request.Header.Set("X-CSRF-Token", "csrf-token")
	request.Header.Set("Idempotency-Key", uuid.NewString())
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusCreated || repository.createCommand.ActorID != accountID || repository.createCommand.TargetCountry != "ZA" || repository.createCommand.Currency != "USD" {
		t.Fatalf("create status=%d command=%#v body=%s", response.Code, repository.createCommand, response.Body.String())
	}
}

func TestImpactRoutesValidateOwnerInputs(t *testing.T) {
	principal := identity.Principal{ID: uuid.NewString(), Verified: true, ExpiresAt: time.Now().Add(time.Hour), Permissions: []string{impactPermission}}
	repository := &repositoryStub{goal: Goal{GoalSummary: GoalSummary{PublicID: uuid.NewString()}}}
	auth := identity.NewMiddleware(authenticatorStub{principal: principal}, "session", "csrf")
	mux := http.NewServeMux()
	NewHandler(repository, auth, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	request := httptest.NewRequest(http.MethodPost, "/api/v3/me/impact/goals", strings.NewReader(`{"goal_type":"career_job","title":"Sans compétences","work_arrangement":"remote","preferred_language":"fr","strategy":"fastest","weekly_hours":8,"currency":"USD","skill_ids":[],"insights_enabled":true}`))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	request.Header.Set("X-CSRF-Token", "csrf-token")
	request.Header.Set("Idempotency-Key", uuid.NewString())
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid goal status=%d body=%s", response.Code, response.Body.String())
	}
	request = httptest.NewRequest(http.MethodGet, "/api/v3/me/impact/goals/not-a-uuid", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusNotFound {
		t.Fatalf("invalid id status=%d", response.Code)
	}
	principal.Permissions = nil
	auth = identity.NewMiddleware(authenticatorStub{principal: principal}, "session", "csrf")
	mux = http.NewServeMux()
	NewHandler(repository, auth, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	request = httptest.NewRequest(http.MethodGet, "/api/v3/me/impact/goals", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("missing permission status=%d", response.Code)
	}
}
