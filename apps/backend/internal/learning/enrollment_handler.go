package learning

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"lms.local/platform/internal/identity"
)

func requireLearningAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		principal, ok := identity.PrincipalFromContext(request.Context())
		if !ok || !principalHasRole(principal, "admin") {
			writeAPIError(writer, http.StatusForbidden, "forbidden", "Administrator access is required.")
			return
		}
		next.ServeHTTP(writer, request)
	})
}

func (handler *DeliveryHandler) adminEnrollments(writer http.ResponseWriter, request *http.Request) {
	values := request.URL.Query()
	status, source := strings.TrimSpace(values.Get("status")), strings.TrimSpace(values.Get("source"))
	if !allowedEnrollmentStatus(status) || !allowedEnrollmentSource(source) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The enrollment status or source is invalid.")
		return
	}
	search, course := strings.TrimSpace(values.Get("search")), strings.TrimSpace(values.Get("course"))
	if len([]rune(search)) > 255 || len(course) > 128 {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "One or more enrollment filters are too long.")
		return
	}
	page, err := handler.repository.ListAdminEnrollments(request.Context(), AdminEnrollmentQuery{
		Search: search, Status: status, Source: source, Course: course, Locale: requestLocale(request),
		Page: positiveInteger(values.Get("page")), PerPage: positiveInteger(values.Get("per_page")),
	})
	if err != nil {
		handler.internalError(writer, request, "list admin enrollments", err)
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: page.Items, Meta: map[string]any{"api_version": "v3", "pagination": page.Page, "summary": page.Summary}})
}

func (handler *DeliveryHandler) adminEnrollmentOptions(writer http.ResponseWriter, request *http.Request) {
	kind, search := strings.TrimSpace(request.URL.Query().Get("kind")), strings.TrimSpace(request.URL.Query().Get("search"))
	if (kind != "accounts" && kind != "courses") || len([]rune(search)) > 255 {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The enrollment option query is invalid.")
		return
	}
	items, err := handler.repository.ListEnrollmentOptions(request.Context(), kind, search, requestLocale(request))
	if err != nil {
		handler.internalError(writer, request, "list enrollment options", err)
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: items, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *DeliveryHandler) createAdminEnrollment(writer http.ResponseWriter, request *http.Request) {
	var payload struct {
		CoursePublicID  string  `json:"course_public_id"`
		LearnerPublicID string  `json:"learner_public_id"`
		AccessExpiresAt *string `json:"access_expires_at"`
	}
	if !decodeEnrollmentJSON(writer, request, &payload) {
		return
	}
	expiresAt, valid := parseOptionalFutureTime(payload.AccessExpiresAt)
	requestID := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !validUUID(payload.CoursePublicID) || !validUUID(payload.LearnerPublicID) || !validUUID(requestID) || !valid {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "Course, learner, expiry and Idempotency-Key must be valid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.CreateManualEnrollment(request.Context(), principal.ID, requestID, AdminEnrollmentCreate{CoursePublicID: payload.CoursePublicID, LearnerPublicID: payload.LearnerPublicID, AccessExpiresAt: expiresAt})
	if handler.writeEnrollmentError(writer, request, "create manual enrollment", err) {
		return
	}
	writeAPIJSON(writer, http.StatusCreated, apiEnvelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *DeliveryHandler) revokeAdminEnrollment(writer http.ResponseWriter, request *http.Request) {
	identifier, requestID := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	var payload struct {
		Reason string `json:"reason"`
	}
	if !decodeEnrollmentJSON(writer, request, &payload) {
		return
	}
	if !validUUID(identifier) || !validUUID(requestID) || strings.TrimSpace(payload.Reason) == "" || len([]rune(strings.TrimSpace(payload.Reason))) > 500 {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "Enrollment, reason and Idempotency-Key must be valid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.RevokeEnrollment(request.Context(), principal.ID, identifier, requestID, AdminEnrollmentRevoke{Reason: payload.Reason})
	if handler.writeEnrollmentError(writer, request, "revoke enrollment", err) {
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *DeliveryHandler) restoreAdminEnrollment(writer http.ResponseWriter, request *http.Request) {
	identifier, requestID := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	var payload struct {
		AccessExpiresAt *string `json:"access_expires_at"`
	}
	if !decodeEnrollmentJSON(writer, request, &payload) {
		return
	}
	expiresAt, valid := parseOptionalFutureTime(payload.AccessExpiresAt)
	if !validUUID(identifier) || !validUUID(requestID) || !valid {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "Enrollment, expiry and Idempotency-Key must be valid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.RestoreEnrollment(request.Context(), principal.ID, identifier, requestID, AdminEnrollmentRestore{AccessExpiresAt: expiresAt})
	if handler.writeEnrollmentError(writer, request, "restore enrollment", err) {
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *DeliveryHandler) updateAdminEnrollmentAccess(writer http.ResponseWriter, request *http.Request) {
	identifier, requestID := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	var payload struct {
		AccessExpiresAt *string `json:"access_expires_at"`
		Unlimited       bool    `json:"unlimited"`
	}
	if !decodeEnrollmentJSON(writer, request, &payload) {
		return
	}
	expiresAt, valid := parseOptionalFutureTime(payload.AccessExpiresAt)
	if !validUUID(identifier) || !validUUID(requestID) || !valid || payload.Unlimited == (expiresAt != nil) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "Choose either unlimited access or a valid future expiry, with valid identifiers.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.UpdateEnrollmentAccess(request.Context(), principal.ID, identifier, requestID, AdminEnrollmentAccess{AccessExpiresAt: expiresAt, Unlimited: payload.Unlimited})
	if handler.writeEnrollmentError(writer, request, "update enrollment access", err) {
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func decodeEnrollmentJSON(writer http.ResponseWriter, request *http.Request, destination any) bool {
	decoder := json.NewDecoder(io.LimitReader(request.Body, 16*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The enrollment payload is invalid.")
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The enrollment payload must contain one JSON object.")
		return false
	}
	return true
}

func parseOptionalFutureTime(value *string) (*time.Time, bool) {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil, true
	}
	parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(*value))
	if err != nil || !parsed.After(time.Now()) {
		return nil, false
	}
	parsed = parsed.UTC()
	return &parsed, true
}

func allowedEnrollmentStatus(value string) bool {
	switch value {
	case "", "active", "completed", "expired", "revoked":
		return true
	}
	return false
}

func allowedEnrollmentSource(value string) bool {
	switch value {
	case "", "purchase", "free", "manual", "gift", "bundle", "subscription", "installment":
		return true
	}
	return false
}

func (handler *DeliveryHandler) writeEnrollmentError(writer http.ResponseWriter, request *http.Request, operation string, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrEnrollmentNotFound):
		writeAPIError(writer, http.StatusNotFound, "enrollment_not_found", "The enrollment, learner or course was not found.")
	case errors.Is(err, ErrEnrollmentExists):
		writeAPIError(writer, http.StatusConflict, "enrollment_exists", "The learner already has active access to this course.")
	case errors.Is(err, ErrEnrollmentOwner):
		writeAPIError(writer, http.StatusUnprocessableEntity, "enrollment_owner_invalid", "A course owner or teacher cannot be enrolled in their own course.")
	case errors.Is(err, ErrEnrollmentInvalid):
		writeAPIError(writer, http.StatusUnprocessableEntity, "enrollment_invalid", "The enrollment change is invalid.")
	case errors.Is(err, ErrEnrollmentIdempotency):
		writeAPIError(writer, http.StatusConflict, "idempotency_conflict", "This Idempotency-Key was already used with another request.")
	default:
		handler.internalError(writer, request, operation, err)
	}
	return true
}
