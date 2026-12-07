package learning

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

type DeliveryHandler struct {
	repository DeliveryRepository
	auth       *identity.Middleware
	logger     *slog.Logger
	files      AssignmentFileStore
}

func NewDeliveryHandler(repository DeliveryRepository, auth *identity.Middleware, logger *slog.Logger, stores ...AssignmentFileStore) *DeliveryHandler {
	var files AssignmentFileStore
	if len(stores) > 0 {
		files = stores[0]
	}
	return &DeliveryHandler{repository: repository, auth: auth, logger: logger, files: files}
}

func (handler *DeliveryHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/v3/me/courses", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.list))))
	mux.Handle("GET /api/v3/me/calendar", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.calendar))))
	mux.Handle("GET /api/v3/me/results", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.results))))
	mux.Handle("GET /api/v3/instructor/courses", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.instructorCourses))))
	mux.Handle("GET /api/v3/instructor/courses/{identifier}/report", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.instructorCourseReport))))
	mux.Handle("GET /api/v3/admin/enrollments", handler.auth.RequireSession(identity.RequireVerified(requireLearningAdmin(identity.RequirePermission("admin_enrollment", http.HandlerFunc(handler.adminEnrollments))))))
	mux.Handle("GET /api/v3/admin/enrollments/options", handler.auth.RequireSession(identity.RequireVerified(requireLearningAdmin(identity.RequirePermission("admin_enrollment", http.HandlerFunc(handler.adminEnrollmentOptions))))))
	mux.Handle("POST /api/v3/admin/enrollments", handler.auth.RequireMutation(identity.RequireVerified(requireLearningAdmin(identity.RequirePermission("admin_enrollment_add_student_to_items", http.HandlerFunc(handler.createAdminEnrollment))))))
	mux.Handle("POST /api/v3/admin/enrollments/{identifier}/revoke", handler.auth.RequireMutation(identity.RequireVerified(requireLearningAdmin(identity.RequirePermission("admin_enrollment_block_access", http.HandlerFunc(handler.revokeAdminEnrollment))))))
	mux.Handle("POST /api/v3/admin/enrollments/{identifier}/restore", handler.auth.RequireMutation(identity.RequireVerified(requireLearningAdmin(identity.RequirePermission("admin_enrollment_enable_access", http.HandlerFunc(handler.restoreAdminEnrollment))))))
	mux.Handle("PATCH /api/v3/admin/enrollments/{identifier}/access", handler.auth.RequireMutation(identity.RequireVerified(requireLearningAdmin(identity.RequirePermission("admin_enrollment", http.HandlerFunc(handler.updateAdminEnrollmentAccess))))))
	mux.Handle("GET /api/v3/learning/{identifier}", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.show))))
	mux.Handle("GET /api/v3/learning/{identifier}/legacy-items/{legacy}", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.resolveLegacyItem))))
	mux.Handle("POST /api/v3/courses/{identifier}/enroll-free", handler.auth.RequireMutation(identity.RequireVerified(http.HandlerFunc(handler.enrollFreeCourse))))
	mux.Handle("PUT /api/v3/learning/{identifier}/items/{item}/completion", handler.auth.RequireMutation(identity.RequireVerified(http.HandlerFunc(handler.completion))))
	mux.Handle("GET /api/v3/learning/{identifier}/quizzes/{item}", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.quizOverview))))
	mux.Handle("POST /api/v3/learning/{identifier}/quizzes/{item}/attempts", handler.auth.RequireMutation(identity.RequireVerified(http.HandlerFunc(handler.startQuiz))))
	mux.Handle("GET /api/v3/learning/{identifier}/quizzes/{item}/attempts/{attempt}", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.quizAttempt))))
	mux.Handle("POST /api/v3/learning/{identifier}/quizzes/{item}/attempts/{attempt}/submit", handler.auth.RequireMutation(identity.RequireVerified(http.HandlerFunc(handler.submitQuiz))))
	mux.Handle("GET /api/v3/instructor/quizzes/reviews", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.quizReviews))))
	mux.Handle("GET /api/v3/instructor/quizzes/{item}/attempts/{attempt}", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.quizReview))))
	mux.Handle("POST /api/v3/instructor/quizzes/{item}/attempts/{attempt}/questions/{question}/grade", handler.auth.RequireMutation(identity.RequireVerified(http.HandlerFunc(handler.gradeQuizAnswer))))
	mux.Handle("GET /api/v3/learning/{identifier}/assignments/{item}", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.assignmentOverview))))
	mux.Handle("GET /api/v3/learning/{identifier}/files/{item}/download", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.courseFile))))
	mux.Handle("GET /api/v3/learning/{identifier}/sessions/{item}", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.liveSessionOverview))))
	mux.Handle("POST /api/v3/learning/{identifier}/sessions/{item}/join", handler.auth.RequireMutation(identity.RequireVerified(http.HandlerFunc(handler.joinLiveSession))))
	mux.Handle("GET /api/v3/learning/{identifier}/items/{item}/note", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.personalNote))))
	mux.Handle("PUT /api/v3/learning/{identifier}/items/{item}/note", handler.auth.RequireMutation(identity.RequireVerified(http.HandlerFunc(handler.savePersonalNote))))
	mux.Handle("DELETE /api/v3/learning/{identifier}/items/{item}/note", handler.auth.RequireMutation(identity.RequireVerified(http.HandlerFunc(handler.deletePersonalNote))))
	mux.Handle("GET /api/v3/learning/{identifier}/notes/{note}/attachment", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.personalNoteAttachment))))
	mux.Handle("POST /api/v3/learning/{identifier}/assignments/{item}/submissions", handler.auth.RequireMutation(identity.RequireVerified(http.HandlerFunc(handler.submitAssignment))))
	mux.Handle("POST /api/v3/instructor/assignments/{item}/attempts/{attempt}/grade", handler.auth.RequireMutation(identity.RequireVerified(http.HandlerFunc(handler.gradeAssignment))))
	mux.Handle("GET /api/v3/instructor/assignments/reviews", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.assignmentReviews))))
	mux.Handle("GET /api/v3/instructor/assignments/{item}/attempts/{attempt}", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.assignmentReview))))
	mux.Handle("GET /api/v3/assignments/{kind}/{attachment}/attachment", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.assignmentAttachment))))
}

func (handler *DeliveryHandler) instructorCourses(writer http.ResponseWriter, request *http.Request) {
	values := request.URL.Query()
	status, courseType, sortValue := strings.TrimSpace(values.Get("status")), strings.TrimSpace(values.Get("type")), strings.TrimSpace(values.Get("sort"))
	if status != "" && status != "active" && status != "pending" && status != "is_draft" && status != "inactive" {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The course status is invalid.")
		return
	}
	if courseType != "" && courseType != "webinar" && courseType != "course" && courseType != "text_lesson" {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The course type is invalid.")
		return
	}
	if sortValue != "" && sortValue != "newest" && sortValue != "oldest" && sortValue != "title" && sortValue != "learners_high" && sortValue != "pending_reviews" {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The course sort is invalid.")
		return
	}
	search := strings.TrimSpace(values.Get("search"))
	if len([]rune(search)) > 255 {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The course search is too long.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	page, err := handler.repository.ListInstructorCourses(request.Context(), principal.ID, InstructorCourseQuery{
		Search: search, Status: status, Type: courseType, Sort: sortValue, Locale: requestLocale(request),
		Page: positiveInteger(values.Get("page")), PerPage: positiveInteger(values.Get("per_page")),
		CanManageAll: principalHasRole(principal, "admin"),
	})
	if err != nil {
		handler.internalError(writer, request, "list instructor courses", err)
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: page.Items, Meta: map[string]any{
		"api_version": "v3", "pagination": page.Page, "summary": page.Summary,
	}})
}

func (handler *DeliveryHandler) instructorCourseReport(writer http.ResponseWriter, request *http.Request) {
	values := request.URL.Query()
	status := strings.TrimSpace(values.Get("status"))
	if status != "" && status != "completed" && status != "in_progress" && status != "not_started" {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The learner progress status is invalid.")
		return
	}
	sortValue := strings.TrimSpace(values.Get("sort"))
	if sortValue != "" && sortValue != "newest" && sortValue != "oldest" && sortValue != "progress_high" && sortValue != "progress_low" && sortValue != "activity_high" && sortValue != "name" {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The learner sort is invalid.")
		return
	}
	identifier, search := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(values.Get("search"))
	if identifier == "" || len(identifier) > 128 || len([]rune(search)) > 255 {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "One or more course report filters are invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	report, err := handler.repository.GetInstructorCourseReport(request.Context(), principal.ID, identifier, InstructorCourseReportQuery{
		Search: search, Status: status, Sort: sortValue, Locale: requestLocale(request),
		Page: positiveInteger(values.Get("page")), PerPage: positiveInteger(values.Get("per_page")),
		CanManageAll: principalHasRole(principal, "admin"),
	})
	if errors.Is(err, ErrNotFound) {
		writeAPIError(writer, http.StatusNotFound, "course_report_not_found", "The course report is unavailable.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "load instructor course report", err)
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: report, Meta: map[string]string{"api_version": "v3"}})
}

func principalHasRole(principal identity.Principal, expected string) bool {
	for _, role := range principal.Roles {
		if role == expected {
			return true
		}
	}
	return false
}

func (handler *DeliveryHandler) results(writer http.ResponseWriter, request *http.Request) {
	values := request.URL.Query()
	kind := strings.TrimSpace(values.Get("kind"))
	if kind != "" && kind != "quiz" && kind != "assignment" {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The result kind is invalid.")
		return
	}
	status := strings.TrimSpace(values.Get("status"))
	if status != "" && status != "passed" && status != "failed" && status != "pending" && status != "in_progress" && status != "expired" {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The result status is invalid.")
		return
	}
	sortValue := strings.TrimSpace(values.Get("sort"))
	if sortValue != "" && sortValue != "newest" && sortValue != "oldest" && sortValue != "grade_high" && sortValue != "grade_low" {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The result sort is invalid.")
		return
	}
	search, course := strings.TrimSpace(values.Get("search")), strings.TrimSpace(values.Get("course"))
	if len([]rune(search)) > 255 || len(course) > 128 {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "One or more result filters are too long.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	page, err := handler.repository.ListResults(request.Context(), principal.ID, LearningResultQuery{
		Kind: kind, Status: status, Search: search, Course: course, Sort: sortValue,
		Locale: requestLocale(request), Page: positiveInteger(values.Get("page")), PerPage: positiveInteger(values.Get("per_page")),
	})
	if err != nil {
		handler.internalError(writer, request, "list learning results", err)
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: page.Items, Meta: map[string]any{
		"api_version": "v3", "pagination": page.Page, "stats": page.Stats,
	}})
}

func (handler *DeliveryHandler) calendar(writer http.ResponseWriter, request *http.Request) {
	locationName := strings.TrimSpace(request.URL.Query().Get("timezone"))
	if locationName == "" {
		locationName = "UTC"
	}
	location, err := time.LoadLocation(locationName)
	if err != nil {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The timezone must be a valid IANA timezone.")
		return
	}
	now := time.Now().In(location)
	defaultFrom := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, location)
	from, err := calendarBoundary(request.URL.Query().Get("from"), defaultFrom, location)
	if err != nil {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The from date must use YYYY-MM-DD.")
		return
	}
	to, err := calendarBoundary(request.URL.Query().Get("to"), from.AddDate(0, 1, 0), location)
	if err != nil {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The to date must use YYYY-MM-DD.")
		return
	}
	if !to.After(from) || to.Sub(from) > 370*24*time.Hour {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The calendar range must be positive and no longer than 370 days.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	events, err := handler.repository.ListCalendar(request.Context(), principal.ID, CalendarQuery{
		From: from.UTC(), To: to.UTC(), Locale: requestLocale(request),
	})
	if err != nil {
		handler.internalError(writer, request, "list learning calendar", err)
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: LearningCalendar{
		Events: events, From: from.UTC(), To: to.UTC(), Timezone: locationName, Total: len(events),
	}, Meta: map[string]string{"api_version": "v3"}})
}

func calendarBoundary(value string, fallback time.Time, location *time.Location) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback, nil
	}
	return time.ParseInLocation("2006-01-02", value, location)
}

func (handler *DeliveryHandler) list(writer http.ResponseWriter, request *http.Request) {
	principal, _ := identity.PrincipalFromContext(request.Context())
	items, err := handler.repository.ListEnrolled(request.Context(), principal.ID, requestLocale(request))
	if err != nil {
		handler.internalError(writer, request, "list enrolled courses", err)
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: items, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *DeliveryHandler) show(writer http.ResponseWriter, request *http.Request) {
	principal, _ := identity.PrincipalFromContext(request.Context())
	view, err := handler.repository.FindLearning(request.Context(), principal.ID, strings.TrimSpace(request.PathValue("identifier")), requestLocale(request))
	if errors.Is(err, ErrAccessDenied) || errors.Is(err, ErrNotFound) {
		writeAPIError(writer, http.StatusForbidden, "course_access_denied", "You do not have access to this course.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "show learning course", err)
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: view, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *DeliveryHandler) resolveLegacyItem(writer http.ResponseWriter, request *http.Request) {
	legacyID := strings.TrimSpace(request.PathValue("legacy"))
	if !validLegacyID(legacyID) {
		writeAPIError(writer, http.StatusNotFound, "legacy_learning_item_not_found", "Learning item not found.")
		return
	}
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if identifier == "" || len(identifier) > 128 {
		writeAPIError(writer, http.StatusNotFound, "legacy_learning_item_not_found", "Learning item not found.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	reference, err := handler.repository.ResolveLegacyLearningItem(
		request.Context(), principal.ID, principal.HasPermission("admin_webinars_edit"), identifier, legacyID,
	)
	if errors.Is(err, ErrLegacyItemNotFound) {
		writeAPIError(writer, http.StatusNotFound, "legacy_learning_item_not_found", "Learning item not found.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "resolve legacy learning item", err)
		return
	}
	writer.Header().Set("Cache-Control", "private, no-store")
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: reference, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *DeliveryHandler) completion(writer http.ResponseWriter, request *http.Request) {
	itemID := strings.TrimSpace(request.PathValue("item"))
	if _, err := uuid.Parse(itemID); err != nil {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The item identifier is invalid.")
		return
	}
	var input struct {
		Completed *bool `json:"completed"`
	}
	decoder := json.NewDecoder(io.LimitReader(request.Body, 8*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || input.Completed == nil {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The completed field is required and must be boolean.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.SetCompletion(
		request.Context(), principal.ID, strings.TrimSpace(request.PathValue("identifier")),
		itemID, *input.Completed,
	)
	if errors.Is(err, ErrItemInvalid) || errors.Is(err, ErrAccessDenied) {
		writeAPIError(writer, http.StatusForbidden, "completion_not_allowed", "This item cannot be changed.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "update learning completion", err)
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *DeliveryHandler) quizOverview(writer http.ResponseWriter, request *http.Request) {
	itemID := strings.TrimSpace(request.PathValue("item"))
	if !validUUID(itemID) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The quiz identifier is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	overview, err := handler.repository.GetQuizOverview(
		request.Context(), principal.ID, strings.TrimSpace(request.PathValue("identifier")), itemID, requestLocale(request),
	)
	if handler.writeQuizError(writer, request, "load quiz overview", err) {
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: overview, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *DeliveryHandler) startQuiz(writer http.ResponseWriter, request *http.Request) {
	itemID := strings.TrimSpace(request.PathValue("item"))
	if !validUUID(itemID) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The quiz identifier is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	attempt, err := handler.repository.StartQuizAttempt(
		request.Context(), principal.ID, strings.TrimSpace(request.PathValue("identifier")), itemID, requestLocale(request),
	)
	if handler.writeQuizError(writer, request, "start quiz attempt", err) {
		return
	}
	writeAPIJSON(writer, http.StatusCreated, apiEnvelope{Success: true, Data: attempt, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *DeliveryHandler) quizAttempt(writer http.ResponseWriter, request *http.Request) {
	itemID, attemptID := strings.TrimSpace(request.PathValue("item")), strings.TrimSpace(request.PathValue("attempt"))
	if !validUUID(itemID) || !validUUID(attemptID) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The quiz or attempt identifier is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	attempt, err := handler.repository.GetQuizAttempt(
		request.Context(), principal.ID, strings.TrimSpace(request.PathValue("identifier")), itemID, attemptID, requestLocale(request),
	)
	if handler.writeQuizError(writer, request, "load quiz attempt", err) {
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: attempt, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *DeliveryHandler) submitQuiz(writer http.ResponseWriter, request *http.Request) {
	itemID, attemptID := strings.TrimSpace(request.PathValue("item")), strings.TrimSpace(request.PathValue("attempt"))
	if !validUUID(itemID) || !validUUID(attemptID) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The quiz or attempt identifier is invalid.")
		return
	}
	var submission QuizSubmission
	decoder := json.NewDecoder(io.LimitReader(request.Body, 256*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&submission); err != nil || submission.Answers == nil || len(submission.Answers) > 500 {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The quiz answers are invalid.")
		return
	}
	seen := make(map[string]struct{}, len(submission.Answers))
	for index := range submission.Answers {
		answer := &submission.Answers[index]
		answer.QuestionPublicID = strings.TrimSpace(answer.QuestionPublicID)
		answer.AnswerPublicID = strings.TrimSpace(answer.AnswerPublicID)
		answer.WrittenAnswer = strings.TrimSpace(answer.WrittenAnswer)
		if !validUUID(answer.QuestionPublicID) || (answer.AnswerPublicID != "" && !validUUID(answer.AnswerPublicID)) ||
			len(answer.WrittenAnswer) > 20000 || (answer.AnswerPublicID != "" && answer.WrittenAnswer != "") ||
			(answer.AnswerPublicID == "" && answer.WrittenAnswer == "") {
			writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "One or more quiz answers are invalid.")
			return
		}
		if _, duplicate := seen[answer.QuestionPublicID]; duplicate {
			writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "A question can only be answered once.")
			return
		}
		seen[answer.QuestionPublicID] = struct{}{}
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	attempt, err := handler.repository.SubmitQuizAttempt(
		request.Context(), principal.ID, strings.TrimSpace(request.PathValue("identifier")), itemID,
		attemptID, requestLocale(request), submission,
	)
	if handler.writeQuizError(writer, request, "submit quiz attempt", err) {
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: attempt, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *DeliveryHandler) quizReviews(writer http.ResponseWriter, request *http.Request) {
	values := request.URL.Query()
	status := strings.TrimSpace(values.Get("status"))
	if status != "" && status != "waiting" && status != "passed" && status != "failed" {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The quiz review status is invalid.")
		return
	}
	search := strings.TrimSpace(values.Get("search"))
	if len([]rune(search)) > 255 {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The search value is too long.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	page, err := handler.repository.ListQuizReviews(request.Context(), principal.ID, QuizReviewQuery{
		Status: status, Search: search, Locale: requestLocale(request),
		Page: positiveInteger(values.Get("page")), PerPage: positiveInteger(values.Get("per_page")),
	})
	if err != nil {
		handler.internalError(writer, request, "list quiz reviews", err)
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: page.Items, Meta: map[string]any{
		"api_version": "v3", "pagination": page.Page,
	}})
}

func (handler *DeliveryHandler) quizReview(writer http.ResponseWriter, request *http.Request) {
	itemID, attemptID := strings.TrimSpace(request.PathValue("item")), strings.TrimSpace(request.PathValue("attempt"))
	if !validUUID(itemID) || !validUUID(attemptID) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The quiz or attempt identifier is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	detail, err := handler.repository.GetQuizReview(request.Context(), principal.ID, itemID, attemptID, requestLocale(request))
	if handler.writeQuizReviewError(writer, request, "load quiz review", err) {
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: detail, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *DeliveryHandler) gradeQuizAnswer(writer http.ResponseWriter, request *http.Request) {
	itemID := strings.TrimSpace(request.PathValue("item"))
	attemptID := strings.TrimSpace(request.PathValue("attempt"))
	questionID := strings.TrimSpace(request.PathValue("question"))
	requestID := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !validUUID(itemID) || !validUUID(attemptID) || !validUUID(questionID) || !validUUID(requestID) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The quiz, attempt, question and Idempotency-Key identifiers must be valid UUIDs.")
		return
	}
	var grade QuizAnswerGrade
	decoder := json.NewDecoder(io.LimitReader(request.Body, 24*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&grade); err != nil {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The descriptive answer grade is invalid.")
		return
	}
	grade.Feedback = strings.TrimSpace(grade.Feedback)
	if grade.Grade < 0 || len([]rune(grade.Feedback)) > 20000 {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The grade or feedback is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	detail, err := handler.repository.GradeQuizAnswer(
		request.Context(), principal.ID, itemID, attemptID, questionID,
		requestLocale(request), requestID, grade,
	)
	if handler.writeQuizReviewError(writer, request, "grade descriptive quiz answer", err) {
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: detail, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *DeliveryHandler) assignmentOverview(writer http.ResponseWriter, request *http.Request) {
	itemID := strings.TrimSpace(request.PathValue("item"))
	if !validUUID(itemID) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The assignment identifier is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	overview, err := handler.repository.GetAssignment(
		request.Context(), principal.ID, strings.TrimSpace(request.PathValue("identifier")), itemID, requestLocale(request),
	)
	if handler.writeAssignmentError(writer, request, "load assignment", err) {
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: overview, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *DeliveryHandler) submitAssignment(writer http.ResponseWriter, request *http.Request) {
	itemID := strings.TrimSpace(request.PathValue("item"))
	requestID := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !validUUID(itemID) || !validUUID(requestID) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The assignment identifier and Idempotency-Key must be valid UUIDs.")
		return
	}
	submission, err := handler.readAssignmentSubmission(writer, request)
	if err != nil {
		if submission.Attachment != nil && handler.files != nil {
			_ = handler.files.Delete(context.WithoutCancel(request.Context()), *submission.Attachment)
		}
		var maximumError *http.MaxBytesError
		switch {
		case errors.Is(err, ErrAssignmentFileTooLarge), errors.As(err, &maximumError):
			writeAPIError(writer, http.StatusRequestEntityTooLarge, "attachment_too_large", "The assignment attachment exceeds the allowed size.")
		case errors.Is(err, ErrAssignmentFileInvalid):
			writeAPIError(writer, http.StatusUnprocessableEntity, "attachment_invalid", "The assignment attachment type or content is not allowed.")
		default:
			writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The assignment submission is invalid.")
		}
		return
	}
	if submission.Attachment != nil {
		defer func() {
			if !submission.Attachment.Persisted && handler.files != nil {
				_ = handler.files.Delete(context.WithoutCancel(request.Context()), *submission.Attachment)
			}
		}()
	}
	submission.Message = strings.TrimSpace(submission.Message)
	if (submission.Message == "" && submission.Attachment == nil) || len([]rune(submission.Message)) > 20000 {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "A message or attachment is required, and messages cannot exceed 20,000 characters.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	overview, err := handler.repository.SubmitAssignment(
		request.Context(), principal.ID, strings.TrimSpace(request.PathValue("identifier")), itemID,
		requestLocale(request), requestID, submission,
	)
	if handler.writeAssignmentError(writer, request, "submit assignment", err) {
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: overview, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *DeliveryHandler) readAssignmentSubmission(writer http.ResponseWriter, request *http.Request) (AssignmentSubmission, error) {
	contentType := request.Header.Get("Content-Type")
	mediaType, _, _ := mime.ParseMediaType(contentType)
	if mediaType != "multipart/form-data" {
		var submission AssignmentSubmission
		decoder := json.NewDecoder(io.LimitReader(request.Body, 24*1024))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&submission); err != nil {
			return AssignmentSubmission{}, err
		}
		return submission, nil
	}
	if handler.files == nil {
		return AssignmentSubmission{}, ErrAssignmentFileUnavailable
	}
	request.Body = http.MaxBytesReader(writer, request.Body, handler.files.MaximumBytes()+1024*1024)
	reader, err := request.MultipartReader()
	if err != nil {
		return AssignmentSubmission{}, err
	}
	var submission AssignmentSubmission
	fileTitle := ""
	for {
		part, nextErr := reader.NextPart()
		if errors.Is(nextErr, io.EOF) {
			break
		}
		if nextErr != nil {
			return submission, nextErr
		}
		name := part.FormName()
		switch name {
		case "message":
			value, readErr := io.ReadAll(io.LimitReader(part, 20_001))
			if readErr != nil || len(value) > 20_000 {
				_ = part.Close()
				return submission, ErrAssignmentFileInvalid
			}
			submission.Message = string(value)
		case "file_title":
			value, readErr := io.ReadAll(io.LimitReader(part, 1_025))
			if readErr != nil || len(value) > 1_024 {
				_ = part.Close()
				return submission, ErrAssignmentFileInvalid
			}
			fileTitle = strings.TrimSpace(string(value))
			if len([]rune(fileTitle)) > 255 {
				_ = part.Close()
				return submission, ErrAssignmentFileInvalid
			}
		case "attachment":
			if submission.Attachment != nil || strings.TrimSpace(part.FileName()) == "" {
				_ = part.Close()
				return submission, ErrAssignmentFileInvalid
			}
			stored, storeErr := handler.files.Store(request.Context(), part, part.FileName())
			if storeErr != nil {
				_ = part.Close()
				return submission, storeErr
			}
			submission.Attachment = &stored
		default:
			_ = part.Close()
			return submission, ErrAssignmentFileInvalid
		}
		_ = part.Close()
	}
	if submission.Attachment != nil {
		if fileTitle == "" {
			fileTitle = submission.Attachment.OriginalName
		}
		submission.Attachment.Title = fileTitle
	}
	return submission, nil
}

func (handler *DeliveryHandler) gradeAssignment(writer http.ResponseWriter, request *http.Request) {
	itemID, attemptID := strings.TrimSpace(request.PathValue("item")), strings.TrimSpace(request.PathValue("attempt"))
	requestID := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !validUUID(itemID) || !validUUID(attemptID) || !validUUID(requestID) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The assignment, attempt and Idempotency-Key identifiers must be valid UUIDs.")
		return
	}
	var grade AssignmentGrade
	decoder := json.NewDecoder(io.LimitReader(request.Body, 24*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&grade); err != nil {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The assignment grade is invalid.")
		return
	}
	grade.Feedback = strings.TrimSpace(grade.Feedback)
	if grade.Grade < 0 || len([]rune(grade.Feedback)) > 20000 {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The grade or feedback is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	overview, err := handler.repository.GradeAssignment(
		request.Context(), principal.ID, itemID, attemptID, requestLocale(request), requestID, grade,
	)
	if handler.writeAssignmentError(writer, request, "grade assignment", err) {
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: overview, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *DeliveryHandler) assignmentReviews(writer http.ResponseWriter, request *http.Request) {
	values := request.URL.Query()
	status := strings.TrimSpace(values.Get("status"))
	if status != "" && status != "not_submitted" && status != "pending" && status != "passed" && status != "not_passed" {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The assignment review status is invalid.")
		return
	}
	search := strings.TrimSpace(values.Get("search"))
	if len([]rune(search)) > 255 {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The search value is too long.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	page, err := handler.repository.ListAssignmentReviews(request.Context(), principal.ID, AssignmentReviewQuery{
		Status: status, Search: search, Locale: requestLocale(request),
		Page: positiveInteger(values.Get("page")), PerPage: positiveInteger(values.Get("per_page")),
	})
	if err != nil {
		handler.internalError(writer, request, "list assignment reviews", err)
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: page.Items, Meta: map[string]any{
		"api_version": "v3", "pagination": page.Page,
	}})
}

func (handler *DeliveryHandler) assignmentReview(writer http.ResponseWriter, request *http.Request) {
	itemID, attemptID := strings.TrimSpace(request.PathValue("item")), strings.TrimSpace(request.PathValue("attempt"))
	if !validUUID(itemID) || !validUUID(attemptID) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The assignment or attempt identifier is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	overview, err := handler.repository.GetAssignmentReview(request.Context(), principal.ID, itemID, attemptID, requestLocale(request))
	if handler.writeAssignmentError(writer, request, "load assignment review", err) {
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: overview, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *DeliveryHandler) assignmentAttachment(writer http.ResponseWriter, request *http.Request) {
	kind, publicID := strings.TrimSpace(request.PathValue("kind")), strings.TrimSpace(request.PathValue("attachment"))
	if (kind != "messages" && kind != "resources") || !validUUID(publicID) {
		writeAPIError(writer, http.StatusNotFound, "attachment_not_found", "Assignment attachment not found.")
		return
	}
	if handler.files == nil {
		writeAPIError(writer, http.StatusServiceUnavailable, "attachment_storage_unavailable", "Assignment storage is temporarily unavailable.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	privileged := principalHasAssignmentAccess(principal)
	attachment, err := handler.repository.GetAssignmentAttachment(request.Context(), principal.ID, privileged, kind, publicID)
	if errors.Is(err, ErrAssignmentAttachment) {
		writeAPIError(writer, http.StatusNotFound, "attachment_not_found", "Assignment attachment not found.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "authorize assignment attachment", err)
		return
	}
	file, err := handler.files.Open(request.Context(), attachment)
	if errors.Is(err, ErrAssignmentFileUnavailable) {
		writeAPIError(writer, http.StatusNotFound, "attachment_unavailable", "Assignment attachment is unavailable.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "open assignment attachment", err)
		return
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil || !stat.Mode().IsRegular() {
		writeAPIError(writer, http.StatusNotFound, "attachment_unavailable", "Assignment attachment is unavailable.")
		return
	}
	contentType := strings.TrimSpace(attachment.MIMEType)
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	name := safeDownloadName(attachment.OriginalName, "attachment")
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": name})
	writer.Header().Set("Content-Type", contentType)
	writer.Header().Set("Content-Disposition", disposition)
	writer.Header().Set("Content-Length", strconv.FormatInt(stat.Size(), 10))
	writer.Header().Set("Cache-Control", "private, no-store")
	http.ServeContent(writer, request, name, stat.ModTime(), file)
}

func (handler *DeliveryHandler) courseFile(writer http.ResponseWriter, request *http.Request) {
	itemID := strings.TrimSpace(request.PathValue("item"))
	if !validUUIDOrLegacyID(itemID) {
		writeAPIError(writer, http.StatusNotFound, "course_file_not_found", "Course file not found.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	download, err := handler.repository.GetCourseFile(
		request.Context(), principal.ID, principal.HasPermission("admin_webinars_edit"),
		strings.TrimSpace(request.PathValue("identifier")), itemID,
	)
	if errors.Is(err, ErrCourseFileNotFound) {
		writeAPIError(writer, http.StatusNotFound, "course_file_not_found", "Course file not found.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "authorize course file", err)
		return
	}
	if download.ExternalURL != "" {
		target, valid := validExternalCourseFileURL(download.ExternalURL)
		if !valid {
			writeAPIError(writer, http.StatusNotFound, "course_file_unavailable", "Course file is unavailable.")
			return
		}
		writer.Header().Set("Cache-Control", "private, no-store")
		writer.Header().Set("Referrer-Policy", "no-referrer")
		http.Redirect(writer, request, target, http.StatusFound)
		return
	}
	if handler.files == nil {
		writeAPIError(writer, http.StatusServiceUnavailable, "course_file_storage_unavailable", "Course file storage is temporarily unavailable.")
		return
	}
	file, err := handler.files.Open(request.Context(), AssignmentAttachmentDownload{
		OriginalName: download.OriginalName,
		StorageDisk:  download.StorageDisk,
		StoragePath:  download.StoragePath,
		MIMEType:     download.MIMEType,
		SizeBytes:    download.SizeBytes,
	})
	if errors.Is(err, ErrAssignmentFileUnavailable) {
		writeAPIError(writer, http.StatusNotFound, "course_file_unavailable", "Course file is unavailable.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "open course file", err)
		return
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil || !stat.Mode().IsRegular() {
		writeAPIError(writer, http.StatusNotFound, "course_file_unavailable", "Course file is unavailable.")
		return
	}
	contentType := strings.TrimSpace(download.MIMEType)
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	name := safeDownloadName(download.OriginalName, "course-file")
	writer.Header().Set("Content-Type", contentType)
	writer.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	writer.Header().Set("Content-Length", strconv.FormatInt(stat.Size(), 10))
	writer.Header().Set("Cache-Control", "private, no-store")
	http.ServeContent(writer, request, name, stat.ModTime(), file)
}

func (handler *DeliveryHandler) liveSessionOverview(writer http.ResponseWriter, request *http.Request) {
	itemID := strings.TrimSpace(request.PathValue("item"))
	if !validUUID(itemID) {
		writeAPIError(writer, http.StatusNotFound, "live_session_not_found", "Live session not found.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	overview, err := handler.repository.GetLiveSession(
		request.Context(), principal.ID, principal.HasPermission("admin_webinars_edit"),
		strings.TrimSpace(request.PathValue("identifier")), itemID, requestLocale(request),
	)
	if errors.Is(err, ErrLiveSessionNotFound) {
		writeAPIError(writer, http.StatusNotFound, "live_session_not_found", "Live session not found.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "load live session", err)
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: overview, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *DeliveryHandler) joinLiveSession(writer http.ResponseWriter, request *http.Request) {
	itemID := strings.TrimSpace(request.PathValue("item"))
	if !validUUID(itemID) {
		writeAPIError(writer, http.StatusNotFound, "live_session_not_found", "Live session not found.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.JoinLiveSession(
		request.Context(), principal.ID, principal.HasPermission("admin_webinars_edit"),
		strings.TrimSpace(request.PathValue("identifier")), itemID, requestLocale(request),
	)
	switch {
	case errors.Is(err, ErrLiveSessionNotFound):
		writeAPIError(writer, http.StatusNotFound, "live_session_not_found", "Live session not found.")
		return
	case errors.Is(err, ErrLiveSessionClosed):
		writeAPIError(writer, http.StatusConflict, "live_session_closed", "The live session is outside its authorized join window.")
		return
	case errors.Is(err, ErrLiveSessionUnavailable):
		writeAPIError(writer, http.StatusNotFound, "live_session_unavailable", "The live session destination is unavailable.")
		return
	case err != nil:
		handler.internalError(writer, request, "join live session", err)
		return
	}
	target, valid := validExternalCourseFileURL(result.RedirectURL)
	if !valid {
		writeAPIError(writer, http.StatusNotFound, "live_session_unavailable", "The live session destination is unavailable.")
		return
	}
	result.RedirectURL = target
	writer.Header().Set("Cache-Control", "private, no-store")
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *DeliveryHandler) personalNote(writer http.ResponseWriter, request *http.Request) {
	itemID := strings.TrimSpace(request.PathValue("item"))
	if !validUUID(itemID) {
		writeAPIError(writer, http.StatusNotFound, "personal_note_not_found", "Personal note not found.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	note, err := handler.repository.GetPersonalNote(request.Context(), principal.ID, strings.TrimSpace(request.PathValue("identifier")), itemID)
	if errors.Is(err, ErrPersonalNoteNotFound) {
		writeAPIError(writer, http.StatusNotFound, "personal_note_not_found", "Personal note not found.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "load personal note", err)
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: note, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *DeliveryHandler) savePersonalNote(writer http.ResponseWriter, request *http.Request) {
	itemID := strings.TrimSpace(request.PathValue("item"))
	if !validUUID(itemID) {
		writeAPIError(writer, http.StatusNotFound, "personal_note_not_found", "Personal note not found.")
		return
	}
	input := PersonalNoteInput{}
	contentType := strings.ToLower(request.Header.Get("Content-Type"))
	if strings.HasPrefix(contentType, "multipart/form-data") {
		if handler.files == nil {
			writeAPIError(writer, http.StatusServiceUnavailable, "personal_note_storage_unavailable", "Personal note storage is temporarily unavailable.")
			return
		}
		request.Body = http.MaxBytesReader(writer, request.Body, handler.files.MaximumBytes()+128*1024)
		if err := request.ParseMultipartForm(128 * 1024); err != nil {
			writeAPIError(writer, http.StatusRequestEntityTooLarge, "attachment_too_large", "The personal note attachment is too large.")
			return
		}
		if request.MultipartForm != nil {
			defer request.MultipartForm.RemoveAll()
		}
		input.Body = request.FormValue("body")
		input.RemoveAttachment = parseFormBoolean(request.FormValue("remove_attachment"))
		part, header, err := request.FormFile("attachment")
		if err == nil {
			defer part.Close()
			stored, storeErr := handler.files.StoreFor(request.Context(), "personal-notes", part, header.Filename)
			if errors.Is(storeErr, ErrAssignmentFileInvalid) {
				writeAPIError(writer, http.StatusUnprocessableEntity, "attachment_invalid", "The personal note attachment type is not allowed.")
				return
			}
			if errors.Is(storeErr, ErrAssignmentFileTooLarge) {
				writeAPIError(writer, http.StatusRequestEntityTooLarge, "attachment_too_large", "The personal note attachment is too large.")
				return
			}
			if storeErr != nil {
				handler.internalError(writer, request, "store personal note attachment", storeErr)
				return
			}
			input.Attachment = &stored
			defer func() {
				if !stored.Persisted {
					_ = handler.files.Delete(context.Background(), stored)
				}
			}()
		} else if !errors.Is(err, http.ErrMissingFile) {
			writeAPIError(writer, http.StatusUnprocessableEntity, "attachment_invalid", "The personal note attachment could not be read.")
			return
		}
	} else {
		var payload struct {
			Body             string `json:"body"`
			RemoveAttachment bool   `json:"remove_attachment"`
		}
		decoder := json.NewDecoder(io.LimitReader(request.Body, 16*1024))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&payload); err != nil {
			writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The personal note payload is invalid.")
			return
		}
		input.Body, input.RemoveAttachment = payload.Body, payload.RemoveAttachment
	}
	if length := len([]rune(strings.TrimSpace(input.Body))); length < 1 || length > 10000 || (input.Attachment != nil && input.RemoveAttachment) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The personal note must contain between 1 and 10000 characters.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.SavePersonalNote(request.Context(), principal.ID, strings.TrimSpace(request.PathValue("identifier")), itemID, input)
	if errors.Is(err, ErrPersonalNoteNotFound) {
		writeAPIError(writer, http.StatusNotFound, "personal_note_not_found", "Personal note target not found.")
		return
	}
	if errors.Is(err, ErrPersonalNoteInvalid) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The personal note is invalid.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "save personal note", err)
		return
	}
	if result.PreviousAttachment != nil && handler.files != nil {
		if err := handler.files.Delete(context.Background(), *result.PreviousAttachment); err != nil {
			handler.logger.Warn("delete replaced personal note attachment", "error", err, "note_id", result.Note.PublicID)
		}
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: result.Note, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *DeliveryHandler) deletePersonalNote(writer http.ResponseWriter, request *http.Request) {
	itemID := strings.TrimSpace(request.PathValue("item"))
	if !validUUID(itemID) {
		writeAPIError(writer, http.StatusNotFound, "personal_note_not_found", "Personal note not found.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	previous, err := handler.repository.DeletePersonalNote(request.Context(), principal.ID, strings.TrimSpace(request.PathValue("identifier")), itemID)
	if errors.Is(err, ErrPersonalNoteNotFound) {
		writeAPIError(writer, http.StatusNotFound, "personal_note_not_found", "Personal note not found.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "delete personal note", err)
		return
	}
	if previous != nil && handler.files != nil {
		if err := handler.files.Delete(context.Background(), *previous); err != nil {
			handler.logger.Warn("delete personal note attachment", "error", err, "item_id", itemID)
		}
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: map[string]bool{"deleted": true}, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *DeliveryHandler) personalNoteAttachment(writer http.ResponseWriter, request *http.Request) {
	noteID := strings.TrimSpace(request.PathValue("note"))
	if !validUUID(noteID) {
		writeAPIError(writer, http.StatusNotFound, "personal_note_not_found", "Personal note attachment not found.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	attachment, err := handler.repository.GetPersonalNoteAttachment(request.Context(), principal.ID, strings.TrimSpace(request.PathValue("identifier")), noteID)
	if errors.Is(err, ErrPersonalNoteNotFound) {
		writeAPIError(writer, http.StatusNotFound, "personal_note_not_found", "Personal note attachment not found.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "authorize personal note attachment", err)
		return
	}
	if handler.files == nil {
		writeAPIError(writer, http.StatusServiceUnavailable, "personal_note_storage_unavailable", "Personal note storage is temporarily unavailable.")
		return
	}
	file, err := handler.files.Open(request.Context(), attachment)
	if errors.Is(err, ErrAssignmentFileUnavailable) {
		writeAPIError(writer, http.StatusNotFound, "personal_note_attachment_unavailable", "Personal note attachment not found.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "open personal note attachment", err)
		return
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil || !stat.Mode().IsRegular() {
		writeAPIError(writer, http.StatusNotFound, "personal_note_attachment_unavailable", "Personal note attachment not found.")
		return
	}
	contentType := strings.TrimSpace(attachment.MIMEType)
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	name := safeDownloadName(attachment.OriginalName, "personal-note-attachment")
	writer.Header().Set("Content-Type", contentType)
	writer.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	writer.Header().Set("Content-Length", strconv.FormatInt(stat.Size(), 10))
	writer.Header().Set("Cache-Control", "private, no-store")
	http.ServeContent(writer, request, name, stat.ModTime(), file)
}

func parseFormBoolean(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "on", "yes":
		return true
	default:
		return false
	}
}

func safeDownloadName(value, fallback string) string {
	name := path.Base(strings.TrimSpace(strings.NewReplacer("\\", "/", "\r", "", "\n", "", "\x00", "").Replace(value)))
	if name == "" || name == "." || name == "/" {
		return fallback
	}
	return name
}

func validExternalCourseFileURL(value string) (string, bool) {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil || parsed.User != nil || parsed.Hostname() == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return "", false
	}
	return parsed.String(), true
}

func principalHasAssignmentAccess(principal identity.Principal) bool {
	return principal.HasPermission("admin_assignments") || principal.HasPermission("assignments_manage")
}

func validUUID(value string) bool {
	_, err := uuid.Parse(value)
	return err == nil
}

func validUUIDOrLegacyID(value string) bool {
	if validUUID(value) {
		return true
	}
	return validLegacyID(value)
}

func validLegacyID(value string) bool {
	legacyID, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	return err == nil && legacyID != 0
}

func (handler *DeliveryHandler) writeQuizError(writer http.ResponseWriter, request *http.Request, operation string, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrAccessDenied), errors.Is(err, ErrNotFound):
		writeAPIError(writer, http.StatusForbidden, "course_access_denied", "You do not have access to this quiz.")
	case errors.Is(err, ErrQuizAttemptNotFound):
		writeAPIError(writer, http.StatusNotFound, "quiz_attempt_not_found", "Quiz attempt not found.")
	case errors.Is(err, ErrQuizAttemptExpired):
		writeAPIError(writer, http.StatusConflict, "quiz_attempt_expired", "The quiz attempt has expired.")
	case errors.Is(err, ErrQuizCannotStart):
		writeAPIError(writer, http.StatusConflict, "quiz_cannot_start", "This quiz cannot be started or resumed.")
	case errors.Is(err, ErrQuizSubmissionInvalid):
		writeAPIError(writer, http.StatusUnprocessableEntity, "quiz_submission_invalid", "The submitted answers do not match this attempt.")
	default:
		handler.internalError(writer, request, operation, err)
	}
	return true
}

func (handler *DeliveryHandler) writeQuizReviewError(writer http.ResponseWriter, request *http.Request, operation string, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrQuizReviewNotFound):
		writeAPIError(writer, http.StatusNotFound, "quiz_review_not_found", "Quiz review not found.")
	case errors.Is(err, ErrQuizReviewGrade):
		writeAPIError(writer, http.StatusUnprocessableEntity, "quiz_review_grade_invalid", "The grade must be within the question scale.")
	case errors.Is(err, ErrQuizReviewIdempotency):
		writeAPIError(writer, http.StatusConflict, "idempotency_conflict", "This Idempotency-Key was already used with another request.")
	default:
		handler.internalError(writer, request, operation, err)
	}
	return true
}

func (handler *DeliveryHandler) writeAssignmentError(writer http.ResponseWriter, request *http.Request, operation string, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrAccessDenied), errors.Is(err, ErrNotFound):
		writeAPIError(writer, http.StatusForbidden, "assignment_access_denied", "You do not have access to this assignment.")
	case errors.Is(err, ErrAssignmentNotFound):
		writeAPIError(writer, http.StatusNotFound, "assignment_attempt_not_found", "Assignment attempt not found.")
	case errors.Is(err, ErrAssignmentDeadline):
		writeAPIError(writer, http.StatusConflict, "assignment_deadline_passed", "The assignment deadline has passed.")
	case errors.Is(err, ErrAssignmentLimit):
		writeAPIError(writer, http.StatusConflict, "assignment_attempt_limit_reached", "The assignment attempt limit has been reached.")
	case errors.Is(err, ErrAssignmentPassed):
		writeAPIError(writer, http.StatusConflict, "assignment_already_passed", "This assignment has already been passed.")
	case errors.Is(err, ErrAssignmentGrade):
		writeAPIError(writer, http.StatusUnprocessableEntity, "assignment_grade_invalid", "The grade must be within the assignment scale.")
	case errors.Is(err, ErrAssignmentIdempotency):
		writeAPIError(writer, http.StatusConflict, "idempotency_conflict", "This Idempotency-Key was already used with another request.")
	case errors.Is(err, ErrAssignmentAttachment):
		writeAPIError(writer, http.StatusNotFound, "attachment_not_found", "Assignment attachment not found.")
	default:
		handler.internalError(writer, request, operation, err)
	}
	return true
}

func (handler *DeliveryHandler) internalError(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "method", request.Method, "path", request.URL.Path)
	writeAPIError(writer, http.StatusInternalServerError, "internal_error", "An unexpected error occurred.")
}
