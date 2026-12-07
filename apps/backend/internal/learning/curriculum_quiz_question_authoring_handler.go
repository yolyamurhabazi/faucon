package learning

import (
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

type CurriculumQuizQuestionAuthoringHandler struct {
	repository CurriculumQuizQuestionAuthoringRepository
	auth       *identity.Middleware
	logger     *slog.Logger
}

func NewCurriculumQuizQuestionAuthoringHandler(repository CurriculumQuizQuestionAuthoringRepository, auth *identity.Middleware, logger *slog.Logger) *CurriculumQuizQuestionAuthoringHandler {
	return &CurriculumQuizQuestionAuthoringHandler{repository: repository, auth: auth, logger: logger}
}

func (handler *CurriculumQuizQuestionAuthoringHandler) RegisterRoutes(mux *http.ServeMux) {
	mutate := func(next http.HandlerFunc) http.Handler {
		return handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission(courseAuthoringPermission, next)))
	}
	mux.Handle("POST /api/v3/instructor/courses/{course}/items/{resource}/questions", mutate(handler.create))
	mux.Handle("PATCH /api/v3/instructor/courses/{course}/items/{resource}/questions/{question}", mutate(handler.update))
	mux.Handle("DELETE /api/v3/instructor/courses/{course}/items/{resource}/questions/{question}", mutate(handler.archive))
	mux.Handle("POST /api/v3/instructor/courses/{course}/items/{resource}/questions/reorder", mutate(handler.reorder))
}

func (handler *CurriculumQuizQuestionAuthoringHandler) create(writer http.ResponseWriter, request *http.Request) {
	command, ok := handler.command(writer, request, false)
	if !ok {
		return
	}
	var input CurriculumQuizQuestionInput
	if !decodeCurriculumJSON(request, &input) || !normalizeQuizQuestionInput(&input) {
		curriculumValidationError(writer)
		return
	}
	result, err := handler.repository.CreateCurriculumQuizQuestion(request.Context(), command, input)
	handler.write(writer, request, result, err, http.StatusCreated, "create quiz question")
}

func (handler *CurriculumQuizQuestionAuthoringHandler) update(writer http.ResponseWriter, request *http.Request) {
	command, ok := handler.command(writer, request, true)
	if !ok {
		return
	}
	var input CurriculumQuizQuestionInput
	if !decodeCurriculumJSON(request, &input) || !normalizeQuizQuestionInput(&input) {
		curriculumValidationError(writer)
		return
	}
	result, err := handler.repository.UpdateCurriculumQuizQuestion(request.Context(), command, input)
	handler.write(writer, request, result, err, http.StatusOK, "update quiz question")
}

func (handler *CurriculumQuizQuestionAuthoringHandler) archive(writer http.ResponseWriter, request *http.Request) {
	command, ok := handler.command(writer, request, true)
	if !ok {
		return
	}
	result, err := handler.repository.ArchiveCurriculumQuizQuestion(request.Context(), command)
	handler.write(writer, request, result, err, http.StatusOK, "archive quiz question")
}

func (handler *CurriculumQuizQuestionAuthoringHandler) reorder(writer http.ResponseWriter, request *http.Request) {
	command, ok := handler.command(writer, request, false)
	if !ok {
		return
	}
	var input CurriculumQuizQuestionReorderInput
	if !decodeCurriculumJSON(request, &input) {
		curriculumValidationError(writer)
		return
	}
	input.QuestionID, input.Direction = strings.TrimSpace(input.QuestionID), strings.TrimSpace(input.Direction)
	if uuid.Validate(input.QuestionID) != nil || (input.Direction != "up" && input.Direction != "down") {
		curriculumValidationError(writer)
		return
	}
	result, err := handler.repository.ReorderCurriculumQuizQuestion(request.Context(), command, input)
	handler.write(writer, request, result, err, http.StatusOK, "reorder quiz question")
}

func (handler *CurriculumQuizQuestionAuthoringHandler) command(writer http.ResponseWriter, request *http.Request, requireQuestion bool) (CurriculumCommand, bool) {
	course, resource, question := strings.TrimSpace(request.PathValue("course")), strings.TrimSpace(request.PathValue("resource")), strings.TrimSpace(request.PathValue("question"))
	if !validCourseIdentifier(course) || uuid.Validate(resource) != nil || (requireQuestion && uuid.Validate(question) != nil) {
		writeAPIError(writer, http.StatusNotFound, "curriculum_not_found", "Quiz content not found.")
		return CurriculumCommand{}, false
	}
	key, ok := courseIdempotencyKey(writer, request)
	if !ok {
		return CurriculumCommand{}, false
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	return CurriculumCommand{ActorID: principal.ID, CourseID: course, ResourceID: resource, SubresourceID: question, IdempotencyKey: key, Locale: requestLocale(request), CanManageAll: principalHasRole(principal, "admin")}, true
}

func (handler *CurriculumQuizQuestionAuthoringHandler) write(writer http.ResponseWriter, request *http.Request, result CurriculumMutation, err error, status int, operation string) {
	if err != nil {
		switch {
		case errors.Is(err, ErrCourseAuthoringNotFound), errors.Is(err, ErrCurriculumResourceNotFound):
			writeAPIError(writer, http.StatusNotFound, "curriculum_not_found", "Quiz content not found.")
		case errors.Is(err, ErrCourseAuthoringLocked), errors.Is(err, ErrCurriculumQuizLocked):
			writeAPIError(writer, http.StatusConflict, "quiz_locked", "Quiz questions cannot be changed after validation or learner attempts.")
		case errors.Is(err, ErrCourseAuthoringIdempotency):
			writeAPIError(writer, http.StatusConflict, "idempotency_conflict", "This idempotency key was already used for another quiz mutation.")
		default:
			handler.logger.Error(operation, "error", err, "method", request.Method, "path", request.URL.Path)
			writeAPIError(writer, http.StatusInternalServerError, "internal_error", "An unexpected error occurred.")
		}
		return
	}
	if result.Reused {
		status = http.StatusOK
	}
	writeAPIJSON(writer, status, apiEnvelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func normalizeQuizQuestionInput(input *CurriculumQuizQuestionInput) bool {
	input.Type, input.Title, input.CorrectText, input.Image, input.Video = strings.TrimSpace(input.Type), strings.TrimSpace(input.Title), strings.TrimSpace(input.CorrectText), strings.TrimSpace(input.Image), strings.TrimSpace(input.Video)
	if (input.Type != "multiple" && input.Type != "descriptive" && input.Type != "true_false") || utf8.RuneCountInString(input.Title) < 3 || utf8.RuneCountInString(input.Title) > 5000 || utf8.RuneCountInString(input.CorrectText) > 5000 || math.IsNaN(input.Grade) || math.IsInf(input.Grade, 0) || math.IsNaN(input.NegativeGrade) || math.IsInf(input.NegativeGrade, 0) || input.Grade <= 0 || input.Grade > 1_000_000 || input.NegativeGrade < 0 || input.NegativeGrade > input.Grade || !validCourseMedia(input.Image) || !validCourseMedia(input.Video) {
		return false
	}
	if input.Type == "descriptive" {
		return len(input.Answers) == 0
	}
	if len(input.Answers) < 2 || len(input.Answers) > 20 || (input.Type == "true_false" && len(input.Answers) != 2) {
		return false
	}
	correct := 0
	for index := range input.Answers {
		input.Answers[index].Title, input.Answers[index].Image = strings.TrimSpace(input.Answers[index].Title), strings.TrimSpace(input.Answers[index].Image)
		if utf8.RuneCountInString(input.Answers[index].Title) < 1 || utf8.RuneCountInString(input.Answers[index].Title) > 1000 || !validCourseMedia(input.Answers[index].Image) {
			return false
		}
		if input.Answers[index].Correct {
			correct++
		}
	}
	return correct == 1
}
