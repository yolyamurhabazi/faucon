package learning

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

type CurriculumActivityAuthoringHandler struct {
	repository CurriculumActivityAuthoringRepository
	auth       *identity.Middleware
	logger     *slog.Logger
	files      AssignmentFileStore
}

func NewCurriculumActivityAuthoringHandler(repository CurriculumActivityAuthoringRepository, auth *identity.Middleware, logger *slog.Logger, stores ...AssignmentFileStore) *CurriculumActivityAuthoringHandler {
	var files AssignmentFileStore
	if len(stores) > 0 {
		files = stores[0]
	}
	return &CurriculumActivityAuthoringHandler{repository: repository, auth: auth, logger: logger, files: files}
}

func (handler *CurriculumActivityAuthoringHandler) RegisterRoutes(mux *http.ServeMux) {
	mutate := func(next http.HandlerFunc) http.Handler {
		return handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission(courseAuthoringPermission, next)))
	}
	for _, route := range []struct {
		pattern string
		handler http.HandlerFunc
	}{
		{"POST /api/v3/instructor/courses/{course}/chapters/{resource}/files", handler.createFile},
		{"POST /api/v3/instructor/courses/{course}/chapters/{resource}/file-uploads", handler.createUploadedFile},
		{"PATCH /api/v3/instructor/courses/{course}/items/{resource}/file", handler.updateFile},
		{"PATCH /api/v3/instructor/courses/{course}/items/{resource}/uploaded-file", handler.updateUploadedFile},
		{"DELETE /api/v3/instructor/courses/{course}/items/{resource}/file", handler.archiveFile},
		{"POST /api/v3/instructor/courses/{course}/chapters/{resource}/sessions", handler.createSession},
		{"PATCH /api/v3/instructor/courses/{course}/items/{resource}/session", handler.updateSession},
		{"DELETE /api/v3/instructor/courses/{course}/items/{resource}/session", handler.archiveSession},
		{"POST /api/v3/instructor/courses/{course}/chapters/{resource}/quizzes", handler.createQuiz},
		{"PATCH /api/v3/instructor/courses/{course}/items/{resource}/quiz", handler.updateQuiz},
		{"DELETE /api/v3/instructor/courses/{course}/items/{resource}/quiz", handler.archiveQuiz},
		{"POST /api/v3/instructor/courses/{course}/chapters/{resource}/assignments", handler.createAssignment},
		{"PATCH /api/v3/instructor/courses/{course}/items/{resource}/assignment", handler.updateAssignment},
		{"DELETE /api/v3/instructor/courses/{course}/items/{resource}/assignment", handler.archiveAssignment},
		{"POST /api/v3/instructor/courses/{course}/items/{resource}/assignment-resources", handler.createAssignmentResource},
		{"PATCH /api/v3/instructor/courses/{course}/items/{resource}/assignment-resources/{subresource}", handler.updateAssignmentResource},
		{"DELETE /api/v3/instructor/courses/{course}/items/{resource}/assignment-resources/{subresource}", handler.archiveAssignmentResource},
		{"POST /api/v3/instructor/courses/{course}/items/{resource}/assignment-resources/{subresource}/move", handler.reorderAssignmentResource},
	} {
		mux.Handle(route.pattern, mutate(route.handler))
	}
}

func (handler *CurriculumActivityAuthoringHandler) createFile(writer http.ResponseWriter, request *http.Request) {
	command, ok := handler.command(writer, request)
	if !ok {
		return
	}
	var input CurriculumCourseFileInput
	if !decodeCurriculumJSON(request, &input) || !normalizeCourseFileInput(&input) {
		curriculumValidationError(writer)
		return
	}
	result, err := handler.repository.CreateCurriculumCourseFile(request.Context(), command, input)
	handler.writeMutation(writer, request, result, err, http.StatusCreated, "create course file")
}

func (handler *CurriculumActivityAuthoringHandler) updateFile(writer http.ResponseWriter, request *http.Request) {
	command, ok := handler.command(writer, request)
	if !ok {
		return
	}
	var input CurriculumCourseFileInput
	if !decodeCurriculumJSON(request, &input) || !normalizeCourseFileInput(&input) {
		curriculumValidationError(writer)
		return
	}
	result, err := handler.repository.UpdateCurriculumCourseFile(request.Context(), command, input)
	handler.writeMutation(writer, request, result, err, http.StatusOK, "update course file")
}

func (handler *CurriculumActivityAuthoringHandler) createUploadedFile(writer http.ResponseWriter, request *http.Request) {
	command, ok := handler.command(writer, request)
	if !ok {
		return
	}
	if handler.files == nil {
		writeAPIError(writer, http.StatusServiceUnavailable, "course_file_storage_unavailable", "Course file storage is temporarily unavailable.")
		return
	}
	request.Body = http.MaxBytesReader(writer, request.Body, handler.files.MaximumBytes()+256*1024)
	if err := request.ParseMultipartForm(256 * 1024); err != nil {
		writeAPIError(writer, http.StatusRequestEntityTooLarge, "course_file_too_large", "The course file is too large.")
		return
	}
	if request.MultipartForm != nil {
		defer request.MultipartForm.RemoveAll()
	}
	metadata := CurriculumUploadedFileMetadataInput{
		Title: strings.TrimSpace(request.FormValue("title")), Description: strings.TrimSpace(request.FormValue("description")),
		Accessibility: strings.TrimSpace(request.FormValue("accessibility")), Downloadable: parseFormBoolean(request.FormValue("downloadable")),
		OnlineViewer: parseFormBoolean(request.FormValue("online_viewer")), AccessAfterDays: parseCourseFormInteger(request.FormValue("access_after_days")),
		CheckPreviousParts: parseFormBoolean(request.FormValue("check_previous_parts")),
	}
	if !normalizeUploadedFileMetadata(&metadata) {
		curriculumValidationError(writer)
		return
	}
	part, header, err := request.FormFile("file")
	if err != nil {
		writeAPIError(writer, http.StatusUnprocessableEntity, "course_file_invalid", "A supported private course file is required.")
		return
	}
	defer part.Close()
	stored, err := handler.files.StoreFor(request.Context(), "course-files", part, header.Filename)
	if errors.Is(err, ErrAssignmentFileInvalid) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "course_file_invalid", "The file extension or detected MIME type is not allowed.")
		return
	}
	if errors.Is(err, ErrAssignmentFileTooLarge) {
		writeAPIError(writer, http.StatusRequestEntityTooLarge, "course_file_too_large", "The course file is too large.")
		return
	}
	if err != nil {
		handler.logger.Error("store private course file", "error", err, "method", request.Method, "path", request.URL.Path)
		writeAPIError(writer, http.StatusInternalServerError, "internal_error", "An unexpected error occurred.")
		return
	}
	input := CurriculumUploadedFileInput{
		CurriculumUploadedFileMetadataInput: metadata,
		OriginalName:                        stored.OriginalName, StorageDisk: stored.StorageDisk, StoragePath: stored.StoragePath,
		MIMEType: stored.MIMEType, SizeBytes: stored.SizeBytes, Checksum: stored.Checksum, ScanStatus: stored.ScanStatus,
	}
	result, mutationErr := handler.repository.CreateCurriculumUploadedFile(request.Context(), command, input)
	if mutationErr != nil || result.Reused {
		if deleteErr := handler.files.Delete(context.WithoutCancel(request.Context()), stored); deleteErr != nil {
			handler.logger.Warn("remove uncommitted course file", "error", deleteErr)
		}
	}
	handler.writeMutation(writer, request, result, mutationErr, http.StatusCreated, "create uploaded course file")
}

func (handler *CurriculumActivityAuthoringHandler) updateUploadedFile(writer http.ResponseWriter, request *http.Request) {
	command, ok := handler.command(writer, request)
	if !ok {
		return
	}
	var input CurriculumUploadedFileMetadataInput
	if !decodeCurriculumJSON(request, &input) || !normalizeUploadedFileMetadata(&input) {
		curriculumValidationError(writer)
		return
	}
	result, err := handler.repository.UpdateCurriculumUploadedFile(request.Context(), command, input)
	handler.writeMutation(writer, request, result, err, http.StatusOK, "update uploaded course file")
}

func (handler *CurriculumActivityAuthoringHandler) archiveFile(writer http.ResponseWriter, request *http.Request) {
	handler.archive(writer, request, handler.repository.ArchiveCurriculumCourseFile, "archive course file")
}

func (handler *CurriculumActivityAuthoringHandler) createSession(writer http.ResponseWriter, request *http.Request) {
	command, ok := handler.command(writer, request)
	if !ok {
		return
	}
	var input CurriculumLiveSessionInput
	if !decodeCurriculumJSON(request, &input) || !normalizeLiveSessionInput(&input) {
		curriculumValidationError(writer)
		return
	}
	result, err := handler.repository.CreateCurriculumLiveSession(request.Context(), command, input)
	handler.writeMutation(writer, request, result, err, http.StatusCreated, "create live session")
}

func (handler *CurriculumActivityAuthoringHandler) updateSession(writer http.ResponseWriter, request *http.Request) {
	command, ok := handler.command(writer, request)
	if !ok {
		return
	}
	var input CurriculumLiveSessionInput
	if !decodeCurriculumJSON(request, &input) || !normalizeLiveSessionInput(&input) {
		curriculumValidationError(writer)
		return
	}
	result, err := handler.repository.UpdateCurriculumLiveSession(request.Context(), command, input)
	handler.writeMutation(writer, request, result, err, http.StatusOK, "update live session")
}

func (handler *CurriculumActivityAuthoringHandler) archiveSession(writer http.ResponseWriter, request *http.Request) {
	handler.archive(writer, request, handler.repository.ArchiveCurriculumLiveSession, "archive live session")
}

func (handler *CurriculumActivityAuthoringHandler) createQuiz(writer http.ResponseWriter, request *http.Request) {
	command, ok := handler.command(writer, request)
	if !ok {
		return
	}
	var input CurriculumQuizInput
	if !decodeCurriculumJSON(request, &input) || !normalizeQuizInput(&input) {
		curriculumValidationError(writer)
		return
	}
	result, err := handler.repository.CreateCurriculumQuiz(request.Context(), command, input)
	handler.writeMutation(writer, request, result, err, http.StatusCreated, "create quiz")
}

func (handler *CurriculumActivityAuthoringHandler) updateQuiz(writer http.ResponseWriter, request *http.Request) {
	command, ok := handler.command(writer, request)
	if !ok {
		return
	}
	var input CurriculumQuizInput
	if !decodeCurriculumJSON(request, &input) || !normalizeQuizInput(&input) {
		curriculumValidationError(writer)
		return
	}
	result, err := handler.repository.UpdateCurriculumQuiz(request.Context(), command, input)
	handler.writeMutation(writer, request, result, err, http.StatusOK, "update quiz")
}

func (handler *CurriculumActivityAuthoringHandler) archiveQuiz(writer http.ResponseWriter, request *http.Request) {
	handler.archive(writer, request, handler.repository.ArchiveCurriculumQuiz, "archive quiz")
}

func (handler *CurriculumActivityAuthoringHandler) createAssignment(writer http.ResponseWriter, request *http.Request) {
	command, ok := handler.command(writer, request)
	if !ok {
		return
	}
	var input CurriculumAssignmentInput
	if !decodeCurriculumJSON(request, &input) || !normalizeAssignmentInput(&input) {
		curriculumValidationError(writer)
		return
	}
	result, err := handler.repository.CreateCurriculumAssignment(request.Context(), command, input)
	handler.writeMutation(writer, request, result, err, http.StatusCreated, "create assignment")
}

func (handler *CurriculumActivityAuthoringHandler) updateAssignment(writer http.ResponseWriter, request *http.Request) {
	command, ok := handler.command(writer, request)
	if !ok {
		return
	}
	var input CurriculumAssignmentInput
	if !decodeCurriculumJSON(request, &input) || !normalizeAssignmentInput(&input) {
		curriculumValidationError(writer)
		return
	}
	result, err := handler.repository.UpdateCurriculumAssignment(request.Context(), command, input)
	handler.writeMutation(writer, request, result, err, http.StatusOK, "update assignment")
}

func (handler *CurriculumActivityAuthoringHandler) archiveAssignment(writer http.ResponseWriter, request *http.Request) {
	handler.archive(writer, request, handler.repository.ArchiveCurriculumAssignment, "archive assignment")
}

func (handler *CurriculumActivityAuthoringHandler) createAssignmentResource(writer http.ResponseWriter, request *http.Request) {
	command, ok := handler.command(writer, request)
	if !ok {
		return
	}
	if handler.files == nil {
		writeAPIError(writer, http.StatusServiceUnavailable, "assignment_resource_storage_unavailable", "Assignment resource storage is temporarily unavailable.")
		return
	}
	request.Body = http.MaxBytesReader(writer, request.Body, handler.files.MaximumBytes()+256*1024)
	if err := request.ParseMultipartForm(256 * 1024); err != nil {
		writeAPIError(writer, http.StatusRequestEntityTooLarge, "assignment_resource_too_large", "The assignment resource is too large.")
		return
	}
	if request.MultipartForm != nil {
		defer request.MultipartForm.RemoveAll()
	}
	part, header, err := request.FormFile("file")
	if err != nil {
		writeAPIError(writer, http.StatusUnprocessableEntity, "assignment_resource_invalid", "A supported assignment resource is required.")
		return
	}
	defer part.Close()
	stored, err := handler.files.StoreFor(request.Context(), "assignment-resources", part, header.Filename)
	if errors.Is(err, ErrAssignmentFileInvalid) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "assignment_resource_invalid", "The file extension or detected MIME type is not allowed.")
		return
	}
	if errors.Is(err, ErrAssignmentFileTooLarge) {
		writeAPIError(writer, http.StatusRequestEntityTooLarge, "assignment_resource_too_large", "The assignment resource is too large.")
		return
	}
	if err != nil {
		handler.logger.Error("store assignment resource", "error", err, "method", request.Method, "path", request.URL.Path)
		writeAPIError(writer, http.StatusInternalServerError, "internal_error", "An unexpected error occurred.")
		return
	}
	input := CurriculumAssignmentResourceInput{
		Title: strings.TrimSpace(request.FormValue("title")), OriginalName: stored.OriginalName,
		StorageDisk: stored.StorageDisk, StoragePath: stored.StoragePath, MIMEType: stored.MIMEType,
		SizeBytes: stored.SizeBytes, Checksum: stored.Checksum, ScanStatus: stored.ScanStatus,
	}
	if input.Title == "" {
		input.Title = stored.OriginalName
	}
	if !normalizeAssignmentResourceInput(&input) {
		_ = handler.files.Delete(context.WithoutCancel(request.Context()), stored)
		curriculumValidationError(writer)
		return
	}
	result, mutationErr := handler.repository.CreateCurriculumAssignmentResource(request.Context(), command, input)
	if mutationErr != nil || result.Reused {
		if deleteErr := handler.files.Delete(context.WithoutCancel(request.Context()), stored); deleteErr != nil {
			handler.logger.Warn("remove uncommitted assignment resource", "error", deleteErr)
		}
	}
	handler.writeMutation(writer, request, result, mutationErr, http.StatusCreated, "create assignment resource")
}

func (handler *CurriculumActivityAuthoringHandler) updateAssignmentResource(writer http.ResponseWriter, request *http.Request) {
	command, ok := handler.command(writer, request)
	if !ok {
		return
	}
	var input CurriculumAssignmentResourceMetadataInput
	if !decodeCurriculumJSON(request, &input) {
		curriculumValidationError(writer)
		return
	}
	input.Title = strings.TrimSpace(input.Title)
	if input.Title == "" || utf8.RuneCountInString(input.Title) > 255 {
		curriculumValidationError(writer)
		return
	}
	result, err := handler.repository.UpdateCurriculumAssignmentResource(request.Context(), command, input)
	handler.writeMutation(writer, request, result, err, http.StatusOK, "update assignment resource")
}

func (handler *CurriculumActivityAuthoringHandler) archiveAssignmentResource(writer http.ResponseWriter, request *http.Request) {
	command, ok := handler.command(writer, request)
	if !ok {
		return
	}
	result, err := handler.repository.ArchiveCurriculumAssignmentResource(request.Context(), command)
	handler.writeMutation(writer, request, result, err, http.StatusOK, "archive assignment resource")
}

func (handler *CurriculumActivityAuthoringHandler) reorderAssignmentResource(writer http.ResponseWriter, request *http.Request) {
	command, ok := handler.command(writer, request)
	if !ok {
		return
	}
	var input CurriculumAssignmentResourceMoveInput
	if !decodeCurriculumJSON(request, &input) || (input.Direction != "up" && input.Direction != "down") {
		curriculumValidationError(writer)
		return
	}
	result, err := handler.repository.ReorderCurriculumAssignmentResource(request.Context(), command, input)
	handler.writeMutation(writer, request, result, err, http.StatusOK, "reorder assignment resource")
}

type curriculumArchive func(context.Context, CurriculumCommand) (CurriculumMutation, error)

func (handler *CurriculumActivityAuthoringHandler) archive(writer http.ResponseWriter, request *http.Request, operation curriculumArchive, label string) {
	command, ok := handler.command(writer, request)
	if !ok {
		return
	}
	result, err := operation(request.Context(), command)
	handler.writeMutation(writer, request, result, err, http.StatusOK, label)
}

func (handler *CurriculumActivityAuthoringHandler) command(writer http.ResponseWriter, request *http.Request) (CurriculumCommand, bool) {
	course, resource := strings.TrimSpace(request.PathValue("course")), strings.TrimSpace(request.PathValue("resource"))
	if !validCourseIdentifier(course) || !validCourseIdentifier(resource) || uuid.Validate(resource) != nil {
		writeAPIError(writer, http.StatusNotFound, "curriculum_not_found", "Course content not found.")
		return CurriculumCommand{}, false
	}
	key, ok := courseIdempotencyKey(writer, request)
	if !ok {
		return CurriculumCommand{}, false
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	subresource := strings.TrimSpace(request.PathValue("subresource"))
	if subresource != "" && uuid.Validate(subresource) != nil {
		writeAPIError(writer, http.StatusNotFound, "curriculum_not_found", "Course content not found.")
		return CurriculumCommand{}, false
	}
	return CurriculumCommand{ActorID: principal.ID, CourseID: course, ResourceID: resource, SubresourceID: subresource, IdempotencyKey: key, Locale: requestLocale(request), CanManageAll: principalHasRole(principal, "admin")}, true
}

func (handler *CurriculumActivityAuthoringHandler) writeMutation(writer http.ResponseWriter, request *http.Request, result CurriculumMutation, err error, status int, operation string) {
	if err != nil {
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
		return
	}
	if result.Reused {
		status = http.StatusOK
	}
	writeAPIJSON(writer, status, apiEnvelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func normalizeCourseFileInput(input *CurriculumCourseFileInput) bool {
	input.Title, input.Description, input.ExternalURL, input.Accessibility = strings.TrimSpace(input.Title), strings.TrimSpace(input.Description), strings.TrimSpace(input.ExternalURL), strings.TrimSpace(input.Accessibility)
	url, valid := validExternalCourseFileURL(input.ExternalURL)
	if valid {
		input.ExternalURL = url
	}
	return validActivityText(input.Title, input.Description) && valid && (input.Accessibility == "free" || input.Accessibility == "paid") && input.AccessAfterDays >= 0 && input.AccessAfterDays <= 36500
}

func normalizeUploadedFileMetadata(input *CurriculumUploadedFileMetadataInput) bool {
	input.Title, input.Description, input.Accessibility = strings.TrimSpace(input.Title), strings.TrimSpace(input.Description), strings.TrimSpace(input.Accessibility)
	return validActivityText(input.Title, input.Description) && (input.Accessibility == "free" || input.Accessibility == "paid") && input.AccessAfterDays >= 0 && input.AccessAfterDays <= 36500
}

func parseCourseFormInteger(value string) int {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return -1
	}
	return parsed
}

var providerPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

func normalizeLiveSessionInput(input *CurriculumLiveSessionInput) bool {
	input.Title, input.Description, input.Provider, input.JoinURL = strings.TrimSpace(input.Title), strings.TrimSpace(input.Description), strings.ToLower(strings.TrimSpace(input.Provider)), strings.TrimSpace(input.JoinURL)
	if input.Provider != "" && !providerPattern.MatchString(input.Provider) {
		return false
	}
	if input.JoinURL != "" {
		url, valid := validExternalCourseFileURL(input.JoinURL)
		if !valid || input.RemoveJoinURL {
			return false
		}
		input.JoinURL = url
	}
	return validActivityText(input.Title, input.Description) && validOptionalInt(input.DurationMinutes, 1, 1440) && input.AccessAfterDays >= 0 && input.AccessAfterDays <= 36500 && input.ExtraJoinMinutes >= 0 && input.ExtraJoinMinutes <= 240 && input.JoinBeforeMinutes >= 0 && input.JoinBeforeMinutes <= 240
}

func normalizeQuizInput(input *CurriculumQuizInput) bool {
	input.Title, input.Description = strings.TrimSpace(input.Title), strings.TrimSpace(input.Description)
	if !validActivityText(input.Title, input.Description) || !validOptionalInt(input.TimeLimitMinutes, 1, 1440) || !validOptionalInt(input.AttemptLimit, 1, 1000) || !validOptionalInt(input.ExpiryDays, 1, 36500) || !validOptionalInt(input.DisplayQuestionCount, 1, 10000) {
		return false
	}
	if invalidNumber(input.PassMark) || invalidNumber(input.TotalMark) || input.PassMark < 0 || input.TotalMark < 0 || input.PassMark > input.TotalMark || input.TotalMark > 1_000_000 {
		return false
	}
	return !input.DisplayLimitedQuestions || input.DisplayQuestionCount != nil
}

func normalizeAssignmentInput(input *CurriculumAssignmentInput) bool {
	input.Title, input.Description = strings.TrimSpace(input.Title), strings.TrimSpace(input.Description)
	return validActivityText(input.Title, input.Description) && !invalidNumber(input.Grade) && !invalidNumber(input.PassGrade) && input.Grade > 0 && input.Grade <= 1_000_000 && input.PassGrade >= 0 && input.PassGrade <= input.Grade && validOptionalInt(input.AttemptLimit, 1, 1000) && validOptionalInt(input.DeadlineDays, 0, 36500) && input.AccessAfterDays >= 0 && input.AccessAfterDays <= 36500
}

func validActivityText(title, description string) bool {
	return utf8.RuneCountInString(title) >= 3 && utf8.RuneCountInString(title) <= 255 && utf8.RuneCountInString(description) <= 5000
}

func validOptionalInt(value *int, minimum, maximum int) bool {
	return value == nil || (*value >= minimum && *value <= maximum)
}
func invalidNumber(value float64) bool { return math.IsNaN(value) || math.IsInf(value, 0) }
