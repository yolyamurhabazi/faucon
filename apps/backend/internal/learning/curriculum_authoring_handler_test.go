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

type curriculumRepositoryStub struct {
	chapterInput CurriculumChapterInput
	lessonInput  CurriculumTextLessonInput
	reordered    bool
}

func (stub *curriculumRepositoryStub) result() CurriculumMutation {
	return CurriculumMutation{Curriculum: CourseCurriculum{CoursePublicID: "10000000-0000-4000-8000-000000000001", CanEdit: true, Chapters: []CurriculumChapter{}}}
}
func (stub *curriculumRepositoryStub) GetCourseCurriculum(context.Context, CurriculumCommand) (CourseCurriculum, error) {
	return stub.result().Curriculum, nil
}
func (stub *curriculumRepositoryStub) CreateCurriculumChapter(_ context.Context, _ CurriculumCommand, input CurriculumChapterInput) (CurriculumMutation, error) {
	stub.chapterInput = input
	return stub.result(), nil
}
func (stub *curriculumRepositoryStub) UpdateCurriculumChapter(_ context.Context, _ CurriculumCommand, input CurriculumChapterInput) (CurriculumMutation, error) {
	stub.chapterInput = input
	return stub.result(), nil
}
func (stub *curriculumRepositoryStub) ArchiveCurriculumChapter(context.Context, CurriculumCommand) (CurriculumMutation, error) {
	return stub.result(), nil
}
func (stub *curriculumRepositoryStub) CreateCurriculumTextLesson(_ context.Context, _ CurriculumCommand, input CurriculumTextLessonInput) (CurriculumMutation, error) {
	stub.lessonInput = input
	return stub.result(), nil
}
func (stub *curriculumRepositoryStub) UpdateCurriculumTextLesson(_ context.Context, _ CurriculumCommand, input CurriculumTextLessonInput) (CurriculumMutation, error) {
	stub.lessonInput = input
	return stub.result(), nil
}
func (stub *curriculumRepositoryStub) ArchiveCurriculumTextLesson(context.Context, CurriculumCommand) (CurriculumMutation, error) {
	return stub.result(), nil
}
func (stub *curriculumRepositoryStub) ReorderCurriculum(context.Context, CurriculumCommand, CurriculumReorderInput) (CurriculumMutation, error) {
	stub.reordered = true
	return stub.result(), nil
}

func newCurriculumTestMux(repository CurriculumAuthoringRepository) *http.ServeMux {
	principal := identity.Principal{ID: "10000000-0000-4000-8000-000000000001", Verified: true, Permissions: []string{courseAuthoringPermission}}
	auth := identity.NewMiddleware(deliveryAuthenticatorStub{principal: principal}, "session", "csrf")
	handler := NewCurriculumAuthoringHandler(repository, auth, slog.New(slog.NewTextHandler(io.Discard, nil)))
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)
	return mux
}

func TestCurriculumHandlerValidatesChapterAndTextLesson(t *testing.T) {
	stub := &curriculumRepositoryStub{}
	mux := newCurriculumTestMux(stub)
	course := "20000000-0000-4000-8000-000000000001"
	chapter := "30000000-0000-4000-8000-000000000001"
	chapterRequest := authorizedCurriculumRequest(http.MethodPost, "/api/v3/instructor/courses/"+course+"/chapters", `{"title":" Fondations ","require_all_contents":true}`)
	chapterResponse := httptest.NewRecorder()
	mux.ServeHTTP(chapterResponse, chapterRequest)
	if chapterResponse.Code != http.StatusCreated || stub.chapterInput.Title != "Fondations" || !stub.chapterInput.RequireAllContent {
		t.Fatalf("chapter creation failed: %d %s", chapterResponse.Code, chapterResponse.Body.String())
	}
	lessonRequest := authorizedCurriculumRequest(http.MethodPost, "/api/v3/instructor/courses/"+course+"/chapters/"+chapter+"/text-lessons", `{"title":"Leçon contrôlée","summary":"Résumé","content":"<p>Contenu</p>","accessibility":"paid","study_time_minutes":30,"access_after_days":1,"check_previous_parts":true,"image":"/store/lesson.webp"}`)
	lessonResponse := httptest.NewRecorder()
	mux.ServeHTTP(lessonResponse, lessonRequest)
	if lessonResponse.Code != http.StatusCreated || stub.lessonInput.Title != "Leçon contrôlée" || stub.lessonInput.Accessibility != "paid" {
		t.Fatalf("lesson creation failed: %d %s", lessonResponse.Code, lessonResponse.Body.String())
	}
	invalid := authorizedCurriculumRequest(http.MethodPost, "/api/v3/instructor/courses/"+course+"/chapters/"+chapter+"/text-lessons", `{"title":"X","accessibility":"public","access_after_days":-1}`)
	invalidResponse := httptest.NewRecorder()
	mux.ServeHTTP(invalidResponse, invalid)
	if invalidResponse.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d", invalidResponse.Code)
	}
}

func TestCurriculumHandlerRequiresCSRF(t *testing.T) {
	stub := &curriculumRepositoryStub{}
	mux := newCurriculumTestMux(stub)
	request := httptest.NewRequest(http.MethodPost, "/api/v3/instructor/courses/20000000-0000-4000-8000-000000000001/curriculum/reorder", strings.NewReader(`{"resource_type":"chapter","resource_id":"30000000-0000-4000-8000-000000000001","direction":"up"}`))
	request.Header.Set("Idempotency-Key", "40000000-0000-4000-8000-000000000001")
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden || stub.reordered {
		t.Fatalf("expected CSRF rejection, got %d", response.Code)
	}
}

func authorizedCurriculumRequest(method, path, body string) *http.Request {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", "40000000-0000-4000-8000-000000000001")
	request.Header.Set("X-CSRF-Token", "csrf-token")
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "csrf-token"})
	return request
}
