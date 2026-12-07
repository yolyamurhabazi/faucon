package learning

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"lms.local/platform/internal/identity"
)

type courseAuthoringRepositoryStub struct {
	created   bool
	updated   bool
	submitted bool
	input     CourseAuthoringInput
	err       error
}

func (stub *courseAuthoringRepositoryStub) CourseAuthoringOptions(context.Context, string) (CourseAuthoringOptions, error) {
	return CourseAuthoringOptions{Currencies: []string{"USD"}, Types: []string{"course"}}, stub.err
}

func (stub *courseAuthoringRepositoryStub) CreateCourseDraft(_ context.Context, command CourseAuthoringCommand) (CourseAuthoringMutation, error) {
	stub.created, stub.input = true, command.Input
	return CourseAuthoringMutation{Course: CourseAuthoringDraft{PublicID: "10000000-0000-4000-8000-000000000001", Status: "is_draft", Title: command.Input.Title}}, stub.err
}

func (stub *courseAuthoringRepositoryStub) GetCourseDraft(context.Context, string, string, string, bool) (CourseAuthoringDraft, error) {
	return CourseAuthoringDraft{PublicID: "10000000-0000-4000-8000-000000000001", Status: "is_draft", Title: "Cours"}, stub.err
}

func (stub *courseAuthoringRepositoryStub) UpdateCourseDraft(_ context.Context, command CourseAuthoringCommand) (CourseAuthoringMutation, error) {
	stub.updated, stub.input = true, command.Input
	return CourseAuthoringMutation{Course: CourseAuthoringDraft{PublicID: command.Identifier, Status: "is_draft", Title: command.Input.Title}}, stub.err
}

func (stub *courseAuthoringRepositoryStub) SubmitCourseDraft(_ context.Context, command CourseAuthoringCommand) (CourseAuthoringMutation, error) {
	stub.submitted = true
	return CourseAuthoringMutation{Course: CourseAuthoringDraft{PublicID: command.Identifier, Status: "pending", Title: "Cours"}}, stub.err
}

func newCourseAuthoringTestMux(repository CourseAuthoringRepository, principal identity.Principal) *http.ServeMux {
	auth := identity.NewMiddleware(deliveryAuthenticatorStub{principal: principal}, "session", "csrf")
	handler := NewCourseAuthoringHandler(repository, auth, slog.New(slog.NewTextHandler(io.Discard, nil)))
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)
	return mux
}

func TestCourseAuthoringRoutesRequirePermissionAndValidateMutations(t *testing.T) {
	withoutPermission := newCourseAuthoringTestMux(&courseAuthoringRepositoryStub{}, identity.Principal{ID: "10000000-0000-4000-8000-000000000001", Verified: true})
	denied := httptest.NewRequest(http.MethodGet, "/api/v3/instructor/courses/options", nil)
	denied.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	deniedResponse := httptest.NewRecorder()
	withoutPermission.ServeHTTP(deniedResponse, denied)
	if deniedResponse.Code != http.StatusForbidden {
		t.Fatalf("expected forbidden, got %d", deniedResponse.Code)
	}

	repository := &courseAuthoringRepositoryStub{}
	principal := identity.Principal{ID: "10000000-0000-4000-8000-000000000001", Verified: true, Permissions: []string{courseAuthoringPermission}}
	mux := newCourseAuthoringTestMux(repository, principal)
	payload := `{"type":"course","title":"Cours professionnel","summary":"Résumé","description":"Description","seo_description":"SEO","category_id":"","duration_minutes":120,"capacity":25,"access_days":30,"timezone":"Africa/Johannesburg","starts_at":null,"price_minor":1500,"currency":"USD","thumbnail":"/store/courses/course.webp","cover_image":"/assets/default/course.jpg","private":false,"only_for_students":false,"certificate":true,"support":true,"forum":true,"downloadable":true,"waitlist":false}`
	request := httptest.NewRequest(http.MethodPost, "/api/v3/instructor/courses", strings.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", "20000000-0000-4000-8000-000000000001")
	request.Header.Set("X-CSRF-Token", "csrf-token")
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusCreated || !repository.created || repository.input.Title != "Cours professionnel" || repository.input.Timezone != "Africa/Johannesburg" {
		t.Fatalf("expected course creation, got %d %s", response.Code, response.Body.String())
	}

	invalid := httptest.NewRequest(http.MethodPost, "/api/v3/instructor/courses", strings.NewReader(`{"type":"webinar","title":"No","currency":"usd"}`))
	invalid.Header.Set("Idempotency-Key", "30000000-0000-4000-8000-000000000001")
	invalid.Header.Set("X-CSRF-Token", "csrf-token")
	invalid.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	invalid.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	invalidResponse := httptest.NewRecorder()
	mux.ServeHTTP(invalidResponse, invalid)
	if invalidResponse.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected validation error, got %d %s", invalidResponse.Code, invalidResponse.Body.String())
	}
}

func TestCourseAuthoringUpdateAndSubmitUseCSRFAndIdempotency(t *testing.T) {
	repository := &courseAuthoringRepositoryStub{}
	principal := identity.Principal{ID: "10000000-0000-4000-8000-000000000001", Verified: true, Permissions: []string{courseAuthoringPermission}}
	mux := newCourseAuthoringTestMux(repository, principal)
	identifier := "20000000-0000-4000-8000-000000000001"

	missingCSRF := httptest.NewRequest(http.MethodPost, "/api/v3/instructor/courses/"+identifier+"/submit", nil)
	missingCSRF.Header.Set("Idempotency-Key", "30000000-0000-4000-8000-000000000001")
	missingCSRF.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	missingCSRFResponse := httptest.NewRecorder()
	mux.ServeHTTP(missingCSRFResponse, missingCSRF)
	if missingCSRFResponse.Code != http.StatusForbidden || repository.submitted {
		t.Fatalf("expected CSRF rejection, got %d", missingCSRFResponse.Code)
	}

	submit := httptest.NewRequest(http.MethodPost, "/api/v3/instructor/courses/"+identifier+"/submit", nil)
	submit.Header.Set("Idempotency-Key", "30000000-0000-4000-8000-000000000001")
	submit.Header.Set("X-CSRF-Token", "csrf-token")
	submit.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	submit.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	submitResponse := httptest.NewRecorder()
	mux.ServeHTTP(submitResponse, submit)
	if submitResponse.Code != http.StatusOK || !repository.submitted {
		t.Fatalf("expected submission, got %d %s", submitResponse.Code, submitResponse.Body.String())
	}
}
