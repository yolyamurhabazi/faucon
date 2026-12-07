package learning

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

type CurriculumAuthoringHandler struct {
	repository CurriculumAuthoringRepository
	auth       *identity.Middleware
	logger     *slog.Logger
}

func NewCurriculumAuthoringHandler(repository CurriculumAuthoringRepository, auth *identity.Middleware, logger *slog.Logger) *CurriculumAuthoringHandler {
	return &CurriculumAuthoringHandler{repository: repository, auth: auth, logger: logger}
}

func (handler *CurriculumAuthoringHandler) RegisterRoutes(mux *http.ServeMux) {
	read := func(next http.HandlerFunc) http.Handler {
		return handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission(courseAuthoringPermission, next)))
	}
	mutate := func(next http.HandlerFunc) http.Handler {
		return handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission(courseAuthoringPermission, next)))
	}
	mux.Handle("GET /api/v3/instructor/courses/{course}/curriculum", read(handler.show))
	mux.Handle("POST /api/v3/instructor/courses/{course}/chapters", mutate(handler.createChapter))
	mux.Handle("PATCH /api/v3/instructor/courses/{course}/chapters/{resource}", mutate(handler.updateChapter))
	mux.Handle("DELETE /api/v3/instructor/courses/{course}/chapters/{resource}", mutate(handler.archiveChapter))
	mux.Handle("POST /api/v3/instructor/courses/{course}/chapters/{resource}/text-lessons", mutate(handler.createTextLesson))
	mux.Handle("PATCH /api/v3/instructor/courses/{course}/items/{resource}/text-lesson", mutate(handler.updateTextLesson))
	mux.Handle("DELETE /api/v3/instructor/courses/{course}/items/{resource}/text-lesson", mutate(handler.archiveTextLesson))
	mux.Handle("POST /api/v3/instructor/courses/{course}/curriculum/reorder", mutate(handler.reorder))
}

func (handler *CurriculumAuthoringHandler) show(writer http.ResponseWriter, request *http.Request) {
	command, ok := handler.command(writer, request, false)
	if !ok {
		return
	}
	curriculum, err := handler.repository.GetCourseCurriculum(request.Context(), command)
	if handler.writeError(writer, request, "load course curriculum", err) {
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: curriculum, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *CurriculumAuthoringHandler) createChapter(writer http.ResponseWriter, request *http.Request) {
	command, ok := handler.command(writer, request, true)
	if !ok {
		return
	}
	var input CurriculumChapterInput
	if !decodeCurriculumJSON(request, &input) || !validCurriculumChapterInput(input) {
		curriculumValidationError(writer)
		return
	}
	input.Title = strings.TrimSpace(input.Title)
	result, err := handler.repository.CreateCurriculumChapter(request.Context(), command, input)
	handler.writeMutation(writer, request, result, err, http.StatusCreated, "create curriculum chapter")
}

func (handler *CurriculumAuthoringHandler) updateChapter(writer http.ResponseWriter, request *http.Request) {
	command, ok := handler.command(writer, request, true)
	if !ok {
		return
	}
	var input CurriculumChapterInput
	if !decodeCurriculumJSON(request, &input) || !validCurriculumChapterInput(input) {
		curriculumValidationError(writer)
		return
	}
	input.Title = strings.TrimSpace(input.Title)
	result, err := handler.repository.UpdateCurriculumChapter(request.Context(), command, input)
	handler.writeMutation(writer, request, result, err, http.StatusOK, "update curriculum chapter")
}

func (handler *CurriculumAuthoringHandler) archiveChapter(writer http.ResponseWriter, request *http.Request) {
	command, ok := handler.command(writer, request, true)
	if !ok {
		return
	}
	result, err := handler.repository.ArchiveCurriculumChapter(request.Context(), command)
	handler.writeMutation(writer, request, result, err, http.StatusOK, "archive curriculum chapter")
}

func (handler *CurriculumAuthoringHandler) createTextLesson(writer http.ResponseWriter, request *http.Request) {
	command, ok := handler.command(writer, request, true)
	if !ok {
		return
	}
	var input CurriculumTextLessonInput
	if !decodeCurriculumJSON(request, &input) || !normalizeTextLessonInput(&input) {
		curriculumValidationError(writer)
		return
	}
	result, err := handler.repository.CreateCurriculumTextLesson(request.Context(), command, input)
	handler.writeMutation(writer, request, result, err, http.StatusCreated, "create curriculum text lesson")
}

func (handler *CurriculumAuthoringHandler) updateTextLesson(writer http.ResponseWriter, request *http.Request) {
	command, ok := handler.command(writer, request, true)
	if !ok {
		return
	}
	var input CurriculumTextLessonInput
	if !decodeCurriculumJSON(request, &input) || !normalizeTextLessonInput(&input) {
		curriculumValidationError(writer)
		return
	}
	result, err := handler.repository.UpdateCurriculumTextLesson(request.Context(), command, input)
	handler.writeMutation(writer, request, result, err, http.StatusOK, "update curriculum text lesson")
}

func (handler *CurriculumAuthoringHandler) archiveTextLesson(writer http.ResponseWriter, request *http.Request) {
	command, ok := handler.command(writer, request, true)
	if !ok {
		return
	}
	result, err := handler.repository.ArchiveCurriculumTextLesson(request.Context(), command)
	handler.writeMutation(writer, request, result, err, http.StatusOK, "archive curriculum text lesson")
}

func (handler *CurriculumAuthoringHandler) reorder(writer http.ResponseWriter, request *http.Request) {
	command, ok := handler.command(writer, request, true)
	if !ok {
		return
	}
	var input CurriculumReorderInput
	if !decodeCurriculumJSON(request, &input) {
		curriculumValidationError(writer)
		return
	}
	input.ResourceType = strings.TrimSpace(input.ResourceType)
	input.ResourceID = strings.TrimSpace(input.ResourceID)
	input.Direction = strings.TrimSpace(input.Direction)
	if (input.ResourceType != "chapter" && input.ResourceType != "item") || (input.Direction != "up" && input.Direction != "down") {
		curriculumValidationError(writer)
		return
	}
	if _, err := uuid.Parse(input.ResourceID); err != nil {
		curriculumValidationError(writer)
		return
	}
	result, err := handler.repository.ReorderCurriculum(request.Context(), command, input)
	handler.writeMutation(writer, request, result, err, http.StatusOK, "reorder curriculum")
}

func (handler *CurriculumAuthoringHandler) command(writer http.ResponseWriter, request *http.Request, mutation bool) (CurriculumCommand, bool) {
	course := strings.TrimSpace(request.PathValue("course"))
	resource := strings.TrimSpace(request.PathValue("resource"))
	if !validCourseIdentifier(course) || (resource != "" && !validCourseIdentifier(resource)) {
		writeAPIError(writer, http.StatusNotFound, "curriculum_not_found", "Course content not found.")
		return CurriculumCommand{}, false
	}
	key := ""
	if mutation {
		var ok bool
		key, ok = courseIdempotencyKey(writer, request)
		if !ok {
			return CurriculumCommand{}, false
		}
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	return CurriculumCommand{ActorID: principal.ID, CourseID: course, ResourceID: resource, IdempotencyKey: key, Locale: requestLocale(request), CanManageAll: principalHasRole(principal, "admin")}, true
}

func (handler *CurriculumAuthoringHandler) writeMutation(writer http.ResponseWriter, request *http.Request, result CurriculumMutation, err error, status int, operation string) {
	if handler.writeError(writer, request, operation, err) {
		return
	}
	if result.Reused {
		status = http.StatusOK
	}
	writeAPIJSON(writer, status, apiEnvelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *CurriculumAuthoringHandler) writeError(writer http.ResponseWriter, request *http.Request, operation string, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrCourseAuthoringNotFound), errors.Is(err, ErrCurriculumResourceNotFound):
		writeAPIError(writer, http.StatusNotFound, "curriculum_not_found", "Course content not found.")
	case errors.Is(err, ErrCourseAuthoringLocked):
		writeAPIError(writer, http.StatusConflict, "course_locked", "This course cannot be changed in its current status.")
	case errors.Is(err, ErrCourseAuthoringIdempotency):
		writeAPIError(writer, http.StatusConflict, "idempotency_conflict", "This idempotency key was already used for another curriculum mutation.")
	default:
		handler.logger.Error(operation, "error", err, "method", request.Method, "path", request.URL.Path)
		writeAPIError(writer, http.StatusInternalServerError, "internal_error", "An unexpected error occurred.")
	}
	return true
}

func decodeCurriculumJSON(request *http.Request, target any) bool {
	decoder := json.NewDecoder(io.LimitReader(request.Body, 128*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return false
	}
	var extra any
	return errors.Is(decoder.Decode(&extra), io.EOF)
}

func validCurriculumChapterInput(input CurriculumChapterInput) bool {
	length := utf8.RuneCountInString(strings.TrimSpace(input.Title))
	return length >= 2 && length <= 255
}

func normalizeTextLessonInput(input *CurriculumTextLessonInput) bool {
	input.Title = strings.TrimSpace(input.Title)
	input.Summary = strings.TrimSpace(input.Summary)
	input.Content = strings.TrimSpace(input.Content)
	input.Accessibility = strings.TrimSpace(input.Accessibility)
	input.Image = strings.TrimSpace(input.Image)
	if utf8.RuneCountInString(input.Title) < 3 || utf8.RuneCountInString(input.Title) > 255 || utf8.RuneCountInString(input.Summary) > 1000 || utf8.RuneCountInString(input.Content) > 100000 {
		return false
	}
	if input.Accessibility != "free" && input.Accessibility != "paid" {
		return false
	}
	if input.StudyTimeMinutes != nil && (*input.StudyTimeMinutes < 1 || *input.StudyTimeMinutes > 10080) {
		return false
	}
	return input.AccessAfterDays >= 0 && input.AccessAfterDays <= 36500 && validCourseMedia(input.Image)
}

func curriculumValidationError(writer http.ResponseWriter) {
	writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "One or more curriculum fields are invalid.")
}
