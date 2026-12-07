package career

import (
	"context"
	"errors"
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

type applicationRepositoryStub struct {
	submitCommand SubmitApplicationCommand
	submitResult  ApplicationMutationResult
	application   Application
	page          ApplicationPage
	err           error
}

func (stub *applicationRepositoryStub) GetApplicationContext(context.Context, string, string, string) (ApplicationContext, error) {
	return ApplicationContext{Job: ApplicationJob{PublicID: uuid.NewString(), Slug: "qa-job", Title: "QA"}, CanApply: true}, stub.err
}
func (stub *applicationRepositoryStub) SubmitApplication(_ context.Context, command SubmitApplicationCommand, _ string) (ApplicationMutationResult, error) {
	stub.submitCommand = command
	return stub.submitResult, stub.err
}
func (stub *applicationRepositoryStub) ListApplicantApplications(context.Context, string, ApplicationQuery) (ApplicationPage, error) {
	return stub.page, stub.err
}
func (stub *applicationRepositoryStub) WithdrawApplication(context.Context, string, string, int, string) (Application, error) {
	return stub.application, stub.err
}
func (stub *applicationRepositoryStub) ListRecruiterApplications(context.Context, string, string, ApplicationQuery) (ApplicationPage, error) {
	return stub.page, stub.err
}
func (stub *applicationRepositoryStub) UpdatePipeline(context.Context, PipelineCommand, string) (Application, error) {
	return stub.application, stub.err
}
func (stub *applicationRepositoryStub) ScheduleInterview(context.Context, InterviewCommand, string) (Application, error) {
	return stub.application, stub.err
}

type careerAuthenticatorStub struct{ principal identity.Principal }

func (stub careerAuthenticatorStub) Authenticate(context.Context, string) (identity.Principal, string, error) {
	return stub.principal, "session", nil
}
func (stub careerAuthenticatorStub) AuthenticateMutation(context.Context, string, string) (identity.Principal, error) {
	return stub.principal, nil
}

func TestApplicationRoutesRequireVerifiedSessionAndCSRF(t *testing.T) {
	principal := identity.Principal{ID: uuid.NewString(), Verified: true, ExpiresAt: time.Now().Add(time.Hour)}
	applications := &applicationRepositoryStub{submitResult: ApplicationMutationResult{Application: Application{PublicID: uuid.NewString(), Status: "received", Version: 1}}}
	auth := identity.NewMiddleware(careerAuthenticatorStub{principal: principal}, "session", "csrf")
	mux := http.NewServeMux()
	NewHandler(&repositoryStub{}, slog.New(slog.NewTextHandler(io.Discard, nil))).EnableApplications(applications, auth).RegisterRoutes(mux)

	unauthenticated := httptest.NewRecorder()
	mux.ServeHTTP(unauthenticated, httptest.NewRequest(http.MethodGet, "/api/v3/me/job-applications", nil))
	if unauthenticated.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status=%d", unauthenticated.Code)
	}

	requestID := uuid.NewString()
	request := httptest.NewRequest(http.MethodPost, "/api/v3/jobs/qa-job/applications", strings.NewReader(`{"cover_letter":"Je candidate"}`))
	request.AddCookie(&http.Cookie{Name: "session", Value: "session-token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	request.Header.Set("X-CSRF-Token", "csrf-token")
	request.Header.Set("Idempotency-Key", requestID)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusCreated || applications.submitCommand.ApplicantID != principal.ID || applications.submitCommand.SubmissionKey != requestID || applications.submitCommand.CoverLetter != "Je candidate" {
		t.Fatalf("unexpected submission status=%d command=%#v body=%s", response.Code, applications.submitCommand, response.Body.String())
	}
	if response.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("cache control=%q", response.Header().Get("Cache-Control"))
	}
}

func TestApplicationRoutesMapConflictsWithoutLeakingErrors(t *testing.T) {
	principal := identity.Principal{ID: uuid.NewString(), Verified: true, ExpiresAt: time.Now().Add(time.Hour)}
	applications := &applicationRepositoryStub{err: ErrVersionConflict}
	auth := identity.NewMiddleware(careerAuthenticatorStub{principal: principal}, "session", "csrf")
	mux := http.NewServeMux()
	NewHandler(&repositoryStub{}, slog.New(slog.NewTextHandler(io.Discard, nil))).EnableApplications(applications, auth).RegisterRoutes(mux)
	request := httptest.NewRequest(http.MethodPost, "/api/v3/me/job-applications/"+uuid.NewString()+"/withdraw", strings.NewReader(`{"version":1}`))
	request.AddCookie(&http.Cookie{Name: "session", Value: "session-token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	request.Header.Set("X-CSRF-Token", "csrf-token")
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), "version_conflict") {
		t.Fatalf("unexpected conflict status=%d body=%s", response.Code, response.Body.String())
	}

	applications.err = errors.New("database password should remain private")
	request = httptest.NewRequest(http.MethodGet, "/api/v3/me/job-applications", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "session-token"})
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusInternalServerError || strings.Contains(response.Body.String(), "database password") {
		t.Fatalf("unexpected internal error status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestInterviewMeetingURLAllowsOnlyHTTPProtocols(t *testing.T) {
	for _, value := range []string{"https://meet.example.test/interview", "http://localhost:3000/room"} {
		if !validHTTPURL(value) {
			t.Fatalf("expected %q to be accepted", value)
		}
	}
	for _, value := range []string{"", "javascript:alert(1)", "data:text/html,test", "//meet.example.test/room", "https:///missing-host"} {
		if validHTTPURL(value) {
			t.Fatalf("expected %q to be rejected", value)
		}
	}
}
