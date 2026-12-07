package research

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

type researchGovernanceStub struct {
	repositoryStub
	report        ReportMutation
	reportCommand ReportCommand
	page          ReportPage
	decision      ReportDecisionMutation
	decisionInput ReportDecisionCommand
}

func (stub *researchGovernanceStub) ReportResearch(_ context.Context, command ReportCommand) (ReportMutation, error) {
	stub.reportCommand = command
	return stub.report, stub.err
}

func (stub *researchGovernanceStub) ListReports(_ context.Context, query ReportQuery) (ReportPage, error) {
	return stub.page, stub.err
}

func (stub *researchGovernanceStub) DecideReport(_ context.Context, command ReportDecisionCommand) (ReportDecisionMutation, error) {
	stub.decisionInput = command
	return stub.decision, stub.err
}

func TestResearchReportRequiresCSRFAndNormalizesInput(t *testing.T) {
	accountID, recordID, reportID, key := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	repository := &researchGovernanceStub{report: ReportMutation{PublicID: reportID, Status: "open"}}
	principal := identity.Principal{ID: accountID, Verified: true, ExpiresAt: time.Now().Add(time.Hour)}
	auth := identity.NewMiddleware(researchAuthenticatorStub{principal: principal}, "session", "csrf")
	mux := http.NewServeMux()
	NewHandler(repository, slog.New(slog.NewTextHandler(io.Discard, nil)), auth).RegisterRoutes(mux)

	request := httptest.NewRequest(http.MethodPost, "/api/v3/research/"+recordID+"/reports", strings.NewReader(`{"reason":"spam"}`))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("missing csrf status=%d body=%s", response.Code, response.Body.String())
	}

	request = httptest.NewRequest(http.MethodPost, "/api/v3/research/"+recordID+"/reports", strings.NewReader(`{"reason":" Privacy ","details":"  Donnée personnelle exposée  "}`))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	request.Header.Set("X-CSRF-Token", "csrf-token")
	request.Header.Set("Idempotency-Key", key)
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusCreated || repository.reportCommand.ActorID != accountID || repository.reportCommand.TargetID != recordID || repository.reportCommand.TargetType != "record" || repository.reportCommand.Reason != "privacy" || repository.reportCommand.Details != "Donnée personnelle exposée" || repository.reportCommand.IdempotencyKey != key {
		t.Fatalf("report status=%d command=%#v body=%s", response.Code, repository.reportCommand, response.Body.String())
	}
}

func TestResearchReportModerationRequiresPermission(t *testing.T) {
	reportID := uuid.NewString()
	repository := &researchGovernanceStub{page: ReportPage{Items: []ModerationReport{}, Page: PageMeta{CurrentPage: 1, PerPage: 12, LastPage: 1}}}
	principal := identity.Principal{ID: uuid.NewString(), Verified: true, ExpiresAt: time.Now().Add(time.Hour)}
	auth := identity.NewMiddleware(researchAuthenticatorStub{principal: principal}, "session", "csrf")
	mux := http.NewServeMux()
	NewHandler(repository, slog.New(slog.NewTextHandler(io.Discard, nil)), auth).RegisterRoutes(mux)

	request := httptest.NewRequest(http.MethodGet, "/api/v3/admin/research/reports", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("admin permission status=%d body=%s", response.Code, response.Body.String())
	}

	principal.Permissions = []string{"admin_research_moderation"}
	auth = identity.NewMiddleware(researchAuthenticatorStub{principal: principal}, "session", "csrf")
	mux = http.NewServeMux()
	NewHandler(repository, slog.New(slog.NewTextHandler(io.Discard, nil)), auth).RegisterRoutes(mux)
	request = httptest.NewRequest(http.MethodPost, "/api/v3/admin/research/reports/"+reportID+"/decide", strings.NewReader(`{"action":"dismiss","note":"Signalement infondé"}`))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	request.Header.Set("X-CSRF-Token", "csrf-token")
	request.Header.Set("Idempotency-Key", uuid.NewString())
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || repository.decisionInput.ModeratorID != principal.ID || repository.decisionInput.Action != "dismiss" || repository.decisionInput.Note != "Signalement infondé" {
		t.Fatalf("admin decision status=%d command=%#v body=%s", response.Code, repository.decisionInput, response.Body.String())
	}
}
