package learning

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

const courseAuthoringPermission = "panel_webinars_create"

type CourseAuthoringHandler struct {
	repository CourseAuthoringRepository
	auth       *identity.Middleware
	logger     *slog.Logger
}

func NewCourseAuthoringHandler(repository CourseAuthoringRepository, auth *identity.Middleware, logger *slog.Logger) *CourseAuthoringHandler {
	return &CourseAuthoringHandler{repository: repository, auth: auth, logger: logger}
}

func (handler *CourseAuthoringHandler) RegisterRoutes(mux *http.ServeMux) {
	read := func(next http.HandlerFunc) http.Handler {
		return handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission(courseAuthoringPermission, next)))
	}
	mutate := func(next http.HandlerFunc) http.Handler {
		return handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission(courseAuthoringPermission, next)))
	}
	mux.Handle("GET /api/v3/instructor/courses/options", read(handler.options))
	mux.Handle("POST /api/v3/instructor/courses", mutate(handler.create))
	mux.Handle("GET /api/v3/instructor/courses/{identifier}/editor", read(handler.show))
	mux.Handle("PATCH /api/v3/instructor/courses/{identifier}/editor", mutate(handler.update))
	mux.Handle("POST /api/v3/instructor/courses/{identifier}/submit", mutate(handler.submit))
}

func (handler *CourseAuthoringHandler) options(writer http.ResponseWriter, request *http.Request) {
	options, err := handler.repository.CourseAuthoringOptions(request.Context(), requestLocale(request))
	if err != nil {
		handler.internalError(writer, request, "load course authoring options", err)
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: options, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *CourseAuthoringHandler) create(writer http.ResponseWriter, request *http.Request) {
	key, ok := courseIdempotencyKey(writer, request)
	if !ok {
		return
	}
	input, ok := decodeCourseAuthoringInput(writer, request)
	if !ok {
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.CreateCourseDraft(request.Context(), CourseAuthoringCommand{
		ActorID: principal.ID, IdempotencyKey: key, Locale: requestLocale(request), CanManageAll: principalHasRole(principal, "admin"), Input: input,
	})
	if handler.writeError(writer, request, "create course draft", err) {
		return
	}
	status := http.StatusCreated
	if result.Reused {
		status = http.StatusOK
	}
	writeAPIJSON(writer, status, apiEnvelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *CourseAuthoringHandler) show(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if !validCourseIdentifier(identifier) {
		writeAPIError(writer, http.StatusNotFound, "course_not_found", "Course not found.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	course, err := handler.repository.GetCourseDraft(request.Context(), principal.ID, identifier, requestLocale(request), principalHasRole(principal, "admin"))
	if handler.writeError(writer, request, "load course draft", err) {
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: course, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *CourseAuthoringHandler) update(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if !validCourseIdentifier(identifier) {
		writeAPIError(writer, http.StatusNotFound, "course_not_found", "Course not found.")
		return
	}
	key, ok := courseIdempotencyKey(writer, request)
	if !ok {
		return
	}
	input, ok := decodeCourseAuthoringInput(writer, request)
	if !ok {
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.UpdateCourseDraft(request.Context(), CourseAuthoringCommand{
		ActorID: principal.ID, Identifier: identifier, IdempotencyKey: key, Locale: requestLocale(request), CanManageAll: principalHasRole(principal, "admin"), Input: input,
	})
	if handler.writeError(writer, request, "update course draft", err) {
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *CourseAuthoringHandler) submit(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if !validCourseIdentifier(identifier) {
		writeAPIError(writer, http.StatusNotFound, "course_not_found", "Course not found.")
		return
	}
	key, ok := courseIdempotencyKey(writer, request)
	if !ok {
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.SubmitCourseDraft(request.Context(), CourseAuthoringCommand{
		ActorID: principal.ID, Identifier: identifier, IdempotencyKey: key, Locale: requestLocale(request), CanManageAll: principalHasRole(principal, "admin"),
	})
	if handler.writeError(writer, request, "submit course draft", err) {
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func decodeCourseAuthoringInput(writer http.ResponseWriter, request *http.Request) (CourseAuthoringInput, bool) {
	var input CourseAuthoringInput
	decoder := json.NewDecoder(io.LimitReader(request.Body, 64*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The course payload is invalid.")
		return CourseAuthoringInput{}, false
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The request must contain one JSON object.")
		return CourseAuthoringInput{}, false
	}
	input.Type = strings.TrimSpace(input.Type)
	input.Title = strings.TrimSpace(input.Title)
	input.Summary = strings.TrimSpace(input.Summary)
	input.Description = strings.TrimSpace(input.Description)
	input.SEODescription = strings.TrimSpace(input.SEODescription)
	input.CategoryID = strings.TrimSpace(input.CategoryID)
	input.Timezone = strings.TrimSpace(input.Timezone)
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	if input.Timezone == "" {
		input.Timezone = "UTC"
	}
	if input.Currency == "" {
		input.Currency = "USD"
	}
	input.Thumbnail = strings.TrimSpace(input.Thumbnail)
	input.CoverImage = strings.TrimSpace(input.CoverImage)
	if !validCourseAuthoringInput(input) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "One or more course fields are invalid.")
		return CourseAuthoringInput{}, false
	}
	return input, true
}

func validCourseAuthoringInput(input CourseAuthoringInput) bool {
	if input.Type != "course" && input.Type != "webinar" && input.Type != "text_lesson" {
		return false
	}
	if !courseRuneLength(input.Title, 3, 255) || !courseRuneLength(input.Summary, 0, 600) || !courseRuneLength(input.Description, 0, 30000) || !courseRuneLength(input.SEODescription, 0, 320) {
		return false
	}
	if input.CategoryID != "" {
		if _, err := uuid.Parse(input.CategoryID); err != nil {
			return false
		}
	}
	if input.DurationMinutes < 0 || input.DurationMinutes > 525600 || input.PriceMinor < 0 || input.PriceMinor > 1_000_000_000_000 {
		return false
	}
	if input.Capacity != nil && (*input.Capacity < 1 || *input.Capacity > 1_000_000) {
		return false
	}
	if input.AccessDays != nil && (*input.AccessDays < 1 || *input.AccessDays > 36500) {
		return false
	}
	if _, err := time.LoadLocation(input.Timezone); err != nil {
		return false
	}
	if input.Type == "webinar" && input.StartsAt == nil {
		return false
	}
	if !courseCurrencyPattern.MatchString(input.Currency) || !validCourseMedia(input.Thumbnail) || !validCourseMedia(input.CoverImage) {
		return false
	}
	return true
}

var courseCurrencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)

func validCourseMedia(value string) bool {
	if value == "" {
		return true
	}
	if (strings.HasPrefix(value, "/store/") || strings.HasPrefix(value, "/assets/")) && !strings.Contains(value, "..") && !strings.ContainsAny(value, "\\\r\n\x00") {
		return len(value) <= 500
	}
	if len(value) > 500 {
		return false
	}
	parsed, err := url.ParseRequestURI(value)
	return err == nil && parsed.Scheme == "https" && parsed.Hostname() != "" && parsed.User == nil
}

func courseRuneLength(value string, minimum, maximum int) bool {
	length := utf8.RuneCountInString(value)
	return length >= minimum && length <= maximum
}

func validCourseIdentifier(value string) bool {
	if value == "" || len(value) > 180 || strings.ContainsAny(value, "\\/\r\n\x00") {
		return false
	}
	return true
}

func courseIdempotencyKey(writer http.ResponseWriter, request *http.Request) (string, bool) {
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if _, err := uuid.Parse(key); err != nil {
		writeAPIError(writer, http.StatusUnprocessableEntity, "idempotency_key_required", "A UUID idempotency key is required.")
		return "", false
	}
	return key, true
}

func (handler *CourseAuthoringHandler) writeError(writer http.ResponseWriter, request *http.Request, operation string, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrCourseAuthoringNotFound):
		writeAPIError(writer, http.StatusNotFound, "course_not_found", "Course not found.")
	case errors.Is(err, ErrCourseAuthoringLocked):
		writeAPIError(writer, http.StatusConflict, "course_locked", "This course cannot be changed in its current status.")
	case errors.Is(err, ErrCourseCategoryNotFound):
		writeAPIError(writer, http.StatusUnprocessableEntity, "category_not_found", "The selected category is unavailable.")
	case errors.Is(err, ErrCourseAuthoringIdempotency):
		writeAPIError(writer, http.StatusConflict, "idempotency_conflict", "This idempotency key was already used for another course mutation.")
	default:
		handler.internalError(writer, request, operation, err)
	}
	return true
}

func (handler *CourseAuthoringHandler) internalError(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "method", request.Method, "path", request.URL.Path)
	writeAPIError(writer, http.StatusInternalServerError, "internal_error", "An unexpected error occurred.")
}
