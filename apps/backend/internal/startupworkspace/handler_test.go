package startupworkspace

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
	create    CreateCommand
	invite    InviteCommand
	response  InvitationResponseCommand
	milestone MilestoneCommand
	decision  ProgramDecisionCommand
	mentoring MentorshipCreateCommand
	status    MentorshipStatusCommand
	result    MutationResult
	err       error
}

func (stub *repositoryStub) Load(context.Context, string) (Workspace, error) {
	return stub.workspace, stub.err
}
func (stub *repositoryStub) Create(_ context.Context, command CreateCommand) (MutationResult, error) {
	stub.create = command
	return stub.result, stub.err
}
func (stub *repositoryStub) Invite(_ context.Context, command InviteCommand) (MutationResult, error) {
	stub.invite = command
	return stub.result, stub.err
}
func (stub *repositoryStub) Respond(_ context.Context, command InvitationResponseCommand) (MutationResult, error) {
	stub.response = command
	return stub.result, stub.err
}
func (stub *repositoryStub) CreateMilestone(_ context.Context, command MilestoneCommand) (MutationResult, error) {
	stub.milestone = command
	return stub.result, stub.err
}
func (stub *repositoryStub) CreateProgram(context.Context, ProgramCreateCommand) (MutationResult, error) {
	return stub.result, stub.err
}
func (stub *repositoryStub) ApplyToProgram(context.Context, ProgramApplyCommand) (MutationResult, error) {
	return stub.result, stub.err
}
func (stub *repositoryStub) ReviewApplication(_ context.Context, command ProgramDecisionCommand) (MutationResult, error) {
	stub.decision = command
	return stub.result, stub.err
}
func (stub *repositoryStub) CreateMentorship(_ context.Context, command MentorshipCreateCommand) (MutationResult, error) {
	stub.mentoring = command
	return stub.result, stub.err
}
func (stub *repositoryStub) UpdateMentorshipStatus(_ context.Context, command MentorshipStatusCommand) (MutationResult, error) {
	stub.status = command
	return stub.result, stub.err
}

type authStub struct{ principal identity.Principal }

func (stub authStub) Authenticate(context.Context, string) (identity.Principal, string, error) {
	return stub.principal, "session", nil
}
func (stub authStub) AuthenticateMutation(context.Context, string, string) (identity.Principal, error) {
	return stub.principal, nil
}

func TestStartupWorkspaceRequiresSessionPermissionAndCSRF(t *testing.T) {
	actorID, key, startupID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	principal := identity.Principal{ID: actorID, Verified: true, ExpiresAt: time.Now().Add(time.Hour), Permissions: []string{readPermission, managePermission}}
	repository := &repositoryStub{workspace: Workspace{Startups: []Startup{}, Invitations: []Startup{}}, result: MutationResult{Kind: "startup", PublicID: startupID, Status: "published"}}
	mux := http.NewServeMux()
	NewHandler(repository, identity.NewMiddleware(authStub{principal}, "session", "csrf"), slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/me/startups", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous status=%d", response.Code)
	}
	request := httptest.NewRequest(http.MethodGet, "/api/v3/me/startups", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("workspace status=%d body=%s", response.Code, response.Body.String())
	}
	body := `{"name":"Startup QA","tagline":"Impact","pitch":"Pitch","sector":"EdTech","stage":"mvp","country":"cd","website":"https://example.test","logo":"/store/logo.png","cover_image":"/store/cover.png"}`
	request = httptest.NewRequest(http.MethodPost, "/api/v3/me/startups", strings.NewReader(body))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("missing csrf status=%d", response.Code)
	}
	request = httptest.NewRequest(http.MethodPost, "/api/v3/me/startups", strings.NewReader(body))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-value"})
	request.Header.Set("X-CSRF-Token", "csrf-value")
	request.Header.Set("Idempotency-Key", key)
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusCreated || repository.create.ActorID != actorID || repository.create.Country != "CD" || repository.create.Name != "Startup QA" {
		t.Fatalf("create status=%d command=%#v body=%s", response.Code, repository.create, response.Body.String())
	}
}

func TestStartupWorkspaceValidatesInvitationsAndMilestones(t *testing.T) {
	actorID, startupID := uuid.NewString(), uuid.NewString()
	principal := identity.Principal{ID: actorID, Verified: true, ExpiresAt: time.Now().Add(time.Hour), Permissions: []string{readPermission, managePermission}}
	repository := &repositoryStub{result: MutationResult{Kind: "invitation", PublicID: startupID, Status: "invited"}}
	mux := http.NewServeMux()
	NewHandler(repository, identity.NewMiddleware(authStub{principal}, "session", "csrf"), slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	request := httptest.NewRequest(http.MethodPost, "/api/v3/me/startups/"+startupID+"/invitations", strings.NewReader(`{"email":"member@example.test","role":"editor","title":"CTO"}`))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-value"})
	request.Header.Set("X-CSRF-Token", "csrf-value")
	request.Header.Set("Idempotency-Key", uuid.NewString())
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusCreated || repository.invite.Email != "member@example.test" || repository.invite.Role != "editor" {
		t.Fatalf("invite status=%d command=%#v body=%s", response.Code, repository.invite, response.Body.String())
	}
	request = httptest.NewRequest(http.MethodPost, "/api/v3/me/startups/"+startupID+"/milestones", strings.NewReader(`{"title":"MVP","description":"Livraison","target_date":"2027-01-15","status":"in_progress"}`))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-value"})
	request.Header.Set("X-CSRF-Token", "csrf-value")
	request.Header.Set("Idempotency-Key", uuid.NewString())
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusCreated || repository.milestone.TargetDate != "2027-01-15" {
		t.Fatalf("milestone status=%d command=%#v body=%s", response.Code, repository.milestone, response.Body.String())
	}
}

func TestIncubationWorkflowValidatesDecisionAndMentorshipCommands(t *testing.T) {
	actorID, startupID, programID, applicationID, sessionID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	principal := identity.Principal{ID: actorID, Verified: true, ExpiresAt: time.Now().Add(time.Hour), Roles: []string{"organization"}, Permissions: []string{readPermission, managePermission, incubationPermission}}
	repository := &repositoryStub{result: MutationResult{Kind: "mentorship", PublicID: sessionID, Status: "scheduled"}}
	mux := http.NewServeMux()
	NewHandler(repository, identity.NewMiddleware(authStub{principal}, "session", "csrf"), slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)

	serve := func(path, body string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
		request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-value"})
		request.Header.Set("X-CSRF-Token", "csrf-value")
		request.Header.Set("Idempotency-Key", uuid.NewString())
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		return response
	}

	response := serve("/api/v3/me/startups/programs/"+programID+"/applications/"+applicationID+"/decision", `{"status":"accepted"}`)
	if response.Code != http.StatusCreated || repository.decision.ProgramID != programID || repository.decision.ApplicationID != applicationID || repository.decision.Status != "accepted" {
		t.Fatalf("decision status=%d command=%#v body=%s", response.Code, repository.decision, response.Body.String())
	}
	response = serve("/api/v3/me/startups/"+startupID+"/mentorship-sessions", `{"program_id":"`+programID+`","mentor_email":"mentor@example.test","scheduled_at":"2030-06-01T10:00:00Z","duration_minutes":60,"meeting_link":"https://meet.example.test/session","agenda":"Stratégie"}`)
	if response.Code != http.StatusCreated || repository.mentoring.StartupID != startupID || repository.mentoring.MentorEmail != "mentor@example.test" || repository.mentoring.DurationMinutes != 60 {
		t.Fatalf("mentorship status=%d command=%#v body=%s", response.Code, repository.mentoring, response.Body.String())
	}
	response = serve("/api/v3/me/startups/mentorship-sessions/"+sessionID+"/status", `{"status":"completed","notes":"Objectifs atteints"}`)
	if response.Code != http.StatusCreated || repository.status.SessionID != sessionID || repository.status.Status != "completed" || repository.status.Notes != "Objectifs atteints" {
		t.Fatalf("mentorship update status=%d command=%#v body=%s", response.Code, repository.status, response.Body.String())
	}
	response = serve("/api/v3/me/startups/"+startupID+"/mentorship-sessions", `{"mentor_email":"mentor@example.test","scheduled_at":"2030-06-01T10:00:00Z","duration_minutes":60,"meeting_link":"javascript:alert(1)","agenda":"Stratégie"}`)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unsafe meeting link status=%d body=%s", response.Code, response.Body.String())
	}
}
