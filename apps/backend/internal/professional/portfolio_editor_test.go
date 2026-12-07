package professional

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

type portfolioEditorStub struct {
	editor         PortfolioEditor
	updateCommand  PortfolioUpdateCommand
	skillCommand   SkillAddCommand
	visibleCommand SkillVisibilityCommand
	result         EditorMutationResult
	err            error
}

func (stub *portfolioEditorStub) LoadPortfolioEditor(context.Context, string, string, bool) (PortfolioEditor, error) {
	return stub.editor, stub.err
}
func (stub *portfolioEditorStub) UpdatePortfolio(_ context.Context, command PortfolioUpdateCommand) (EditorMutationResult, error) {
	stub.updateCommand = command
	return stub.result, stub.err
}
func (stub *portfolioEditorStub) AddPortfolioSkill(_ context.Context, command SkillAddCommand) (EditorMutationResult, error) {
	stub.skillCommand = command
	return stub.result, stub.err
}
func (stub *portfolioEditorStub) SetPortfolioSkillVisibility(_ context.Context, command SkillVisibilityCommand) (EditorMutationResult, error) {
	stub.visibleCommand = command
	return stub.result, stub.err
}

func TestPortfolioEditorRequiresSessionPermissionCSRFAndIdempotency(t *testing.T) {
	accountID, skillID, key := uuid.NewString(), uuid.NewString(), uuid.NewString()
	principal := identity.Principal{ID: accountID, Verified: true, ExpiresAt: time.Now().Add(time.Hour), Permissions: []string{portfolioPermission, skillsPermission}}
	stub := &portfolioEditorStub{editor: PortfolioEditor{Profile: EditablePortfolio{Slug: "ada"}, Skills: []ManagedSkill{}, SkillCatalog: []SkillCatalogItem{}, CanManageSkills: true}, result: EditorMutationResult{Kind: "profile", PublicID: uuid.NewString(), Status: "updated"}}
	auth := identity.NewMiddleware(dashboardAuthenticatorStub{principal: principal}, "session", "csrf")
	mux := http.NewServeMux()
	NewHandler(&repositoryStub{}, slog.New(slog.NewTextHandler(io.Discard, nil))).EnablePortfolioEditor(stub, auth).RegisterRoutes(mux)

	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v3/me/professional/profile", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous status=%d", response.Code)
	}
	request := httptest.NewRequest(http.MethodGet, "/api/v3/me/professional/profile", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "ada") {
		t.Fatalf("editor status=%d body=%s", response.Code, response.Body.String())
	}

	body := `{"slug":"ada-impact","professional_title":"Ingénieure","summary":"Systèmes sûrs","availability":"open_to_both","location":"Kinshasa","preferred_work_arrangement":"remote","preferred_currency":"usd","is_public":true,"analytics_consent":false}`
	request = httptest.NewRequest(http.MethodPut, "/api/v3/me/professional/profile", strings.NewReader(body))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("missing csrf status=%d", response.Code)
	}
	request = httptest.NewRequest(http.MethodPut, "/api/v3/me/professional/profile", strings.NewReader(body))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	request.Header.Set("X-CSRF-Token", "csrf-token")
	request.Header.Set("Idempotency-Key", key)
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusCreated || stub.updateCommand.ActorID != accountID || stub.updateCommand.PreferredCurrency != "USD" || stub.updateCommand.Slug != "ada-impact" {
		t.Fatalf("update status=%d command=%#v body=%s", response.Code, stub.updateCommand, response.Body.String())
	}

	stub.result = EditorMutationResult{Kind: "skill", PublicID: skillID, Status: "learning"}
	request = httptest.NewRequest(http.MethodPost, "/api/v3/me/professional/skills", strings.NewReader(`{"skill_id":"`+skillID+`","level":2,"status":"learning"}`))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	request.Header.Set("X-CSRF-Token", "csrf-token")
	request.Header.Set("Idempotency-Key", uuid.NewString())
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusCreated || stub.skillCommand.SkillID != skillID || stub.skillCommand.Level != 2 {
		t.Fatalf("skill status=%d command=%#v", response.Code, stub.skillCommand)
	}
}

func TestPortfolioEditorRejectsUnsafeOrUnauthorizedMutations(t *testing.T) {
	principal := identity.Principal{ID: uuid.NewString(), Verified: true, ExpiresAt: time.Now().Add(time.Hour), Permissions: []string{portfolioPermission}}
	stub := &portfolioEditorStub{}
	auth := identity.NewMiddleware(dashboardAuthenticatorStub{principal: principal}, "session", "csrf")
	mux := http.NewServeMux()
	NewHandler(&repositoryStub{}, slog.New(slog.NewTextHandler(io.Discard, nil))).EnablePortfolioEditor(stub, auth).RegisterRoutes(mux)
	request := httptest.NewRequest(http.MethodPut, "/api/v3/me/professional/profile", strings.NewReader(`{"slug":"bad slug","availability":"unavailable","is_public":true,"analytics_consent":false}`))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	request.Header.Set("X-CSRF-Token", "csrf-token")
	request.Header.Set("Idempotency-Key", uuid.NewString())
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid profile status=%d", response.Code)
	}
	request = httptest.NewRequest(http.MethodPost, "/api/v3/me/professional/skills", strings.NewReader(`{"skill_id":"`+uuid.NewString()+`","level":1,"status":"declared"}`))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	request.Header.Set("X-CSRF-Token", "csrf-token")
	request.Header.Set("Idempotency-Key", uuid.NewString())
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("missing skill permission status=%d", response.Code)
	}
}
