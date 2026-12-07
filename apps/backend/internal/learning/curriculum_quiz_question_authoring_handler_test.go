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

type curriculumQuizQuestionRepositoryStub struct {
	command   CurriculumCommand
	question  CurriculumQuizQuestionInput
	reorder   CurriculumQuizQuestionReorderInput
	operation string
}

func (stub *curriculumQuizQuestionRepositoryStub) result() CurriculumMutation {
	return CurriculumMutation{Curriculum: CourseCurriculum{CoursePublicID: "10000000-0000-4000-8000-000000000001", CanEdit: true, Chapters: []CurriculumChapter{}}}
}

func (stub *curriculumQuizQuestionRepositoryStub) CreateCurriculumQuizQuestion(_ context.Context, command CurriculumCommand, input CurriculumQuizQuestionInput) (CurriculumMutation, error) {
	stub.command, stub.question, stub.operation = command, input, "create"
	return stub.result(), nil
}

func (stub *curriculumQuizQuestionRepositoryStub) UpdateCurriculumQuizQuestion(_ context.Context, command CurriculumCommand, input CurriculumQuizQuestionInput) (CurriculumMutation, error) {
	stub.command, stub.question, stub.operation = command, input, "update"
	return stub.result(), nil
}

func (stub *curriculumQuizQuestionRepositoryStub) ArchiveCurriculumQuizQuestion(_ context.Context, command CurriculumCommand) (CurriculumMutation, error) {
	stub.command, stub.operation = command, "archive"
	return stub.result(), nil
}

func (stub *curriculumQuizQuestionRepositoryStub) ReorderCurriculumQuizQuestion(_ context.Context, command CurriculumCommand, input CurriculumQuizQuestionReorderInput) (CurriculumMutation, error) {
	stub.command, stub.reorder, stub.operation = command, input, "reorder"
	return stub.result(), nil
}

func newCurriculumQuizQuestionTestMux(repository CurriculumQuizQuestionAuthoringRepository) *http.ServeMux {
	principal := identity.Principal{ID: "10000000-0000-4000-8000-000000000001", Verified: true, Permissions: []string{courseAuthoringPermission}}
	auth := identity.NewMiddleware(deliveryAuthenticatorStub{principal: principal}, "session", "csrf")
	handler := NewCurriculumQuizQuestionAuthoringHandler(repository, auth, slog.New(slog.NewTextHandler(io.Discard, nil)))
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)
	return mux
}

func TestCurriculumQuizQuestionHandlerAcceptsSupportedTypesAndReorder(t *testing.T) {
	stub := &curriculumQuizQuestionRepositoryStub{}
	mux := newCurriculumQuizQuestionTestMux(stub)
	course, quiz, question := "20000000-0000-4000-8000-000000000001", "30000000-0000-4000-8000-000000000001", "50000000-0000-4000-8000-000000000001"
	base := "/api/v3/instructor/courses/" + course + "/items/" + quiz + "/questions"

	multiple := authorizedCurriculumRequest(http.MethodPost, base, `{"type":"multiple","title":" Quelle réponse est correcte ? ","grade":4,"negative_grade":1,"image":"/store/question.webp","video":"https://media.example.test/question.mp4","answers":[{"title":"Réponse A","correct":true,"image":""},{"title":"Réponse B","correct":false,"image":""}]}`)
	multipleResponse := httptest.NewRecorder()
	mux.ServeHTTP(multipleResponse, multiple)
	if multipleResponse.Code != http.StatusCreated || stub.operation != "create" || stub.question.Title != "Quelle réponse est correcte ?" || len(stub.question.Answers) != 2 || !stub.question.Answers[0].Correct {
		t.Fatalf("multiple-choice creation failed: %d %s", multipleResponse.Code, multipleResponse.Body.String())
	}

	descriptive := authorizedCurriculumRequest(http.MethodPatch, base+"/"+question, `{"type":"descriptive","title":"Expliquez la solution","correct_text":"Réponse indicative privée","grade":5,"negative_grade":0,"answers":[]}`)
	descriptiveResponse := httptest.NewRecorder()
	mux.ServeHTTP(descriptiveResponse, descriptive)
	if descriptiveResponse.Code != http.StatusOK || stub.operation != "update" || stub.command.SubresourceID != question || stub.question.CorrectText != "Réponse indicative privée" {
		t.Fatalf("descriptive update failed: %d %s", descriptiveResponse.Code, descriptiveResponse.Body.String())
	}

	reorder := authorizedCurriculumRequest(http.MethodPost, base+"/reorder", `{"question_id":"`+question+`","direction":"up"}`)
	reorderResponse := httptest.NewRecorder()
	mux.ServeHTTP(reorderResponse, reorder)
	if reorderResponse.Code != http.StatusOK || stub.operation != "reorder" || stub.reorder.QuestionID != question || stub.reorder.Direction != "up" {
		t.Fatalf("question reorder failed: %d %s", reorderResponse.Code, reorderResponse.Body.String())
	}
}

func TestCurriculumQuizQuestionHandlerRejectsInvalidAndUnsafeInputs(t *testing.T) {
	stub := &curriculumQuizQuestionRepositoryStub{}
	mux := newCurriculumQuizQuestionTestMux(stub)
	base := "/api/v3/instructor/courses/20000000-0000-4000-8000-000000000001/items/30000000-0000-4000-8000-000000000001/questions"
	invalid := []string{
		`{"type":"multiple","title":"Question valide","grade":1,"negative_grade":0,"answers":[{"title":"A","correct":false},{"title":"B","correct":false}]}`,
		`{"type":"multiple","title":"Question valide","grade":1,"negative_grade":0,"answers":[{"title":"A","correct":true},{"title":"B","correct":true}]}`,
		`{"type":"true_false","title":"Question valide","grade":1,"negative_grade":0,"answers":[{"title":"Vrai","correct":true},{"title":"Faux","correct":false},{"title":"Autre","correct":false}]}`,
		`{"type":"descriptive","title":"Question valide","grade":1,"negative_grade":0,"answers":[{"title":"Interdit","correct":true}]}`,
		`{"type":"multiple","title":"Question valide","grade":1,"negative_grade":0,"image":"javascript:alert(1)","answers":[{"title":"A","correct":true},{"title":"B","correct":false}]}`,
		`{"type":"multiple","title":"Question valide","grade":1,"negative_grade":2,"answers":[{"title":"A","correct":true},{"title":"B","correct":false}]}`,
	}
	for index, body := range invalid {
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, authorizedCurriculumRequest(http.MethodPost, base, body))
		if response.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid case %d expected 422, got %d: %s", index, response.Code, response.Body.String())
		}
	}
	if stub.operation != "" {
		t.Fatalf("repository must not receive invalid input, got %s", stub.operation)
	}
}

func TestCurriculumQuizQuestionHandlerRequiresCSRF(t *testing.T) {
	stub := &curriculumQuizQuestionRepositoryStub{}
	mux := newCurriculumQuizQuestionTestMux(stub)
	request := httptest.NewRequest(http.MethodPost, "/api/v3/instructor/courses/20000000-0000-4000-8000-000000000001/items/30000000-0000-4000-8000-000000000001/questions", strings.NewReader(`{"type":"descriptive","title":"Question protégée","grade":1,"negative_grade":0,"answers":[]}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", "40000000-0000-4000-8000-000000000001")
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden || stub.operation != "" {
		t.Fatalf("expected CSRF rejection, got %d", response.Code)
	}
}
