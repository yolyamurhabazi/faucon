package learning

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"

	"lms.local/platform/internal/identity"
)

var courseIdentifierPattern = regexp.MustCompile(`^[A-Za-z0-9-]{1,128}$`)

func (handler *DeliveryHandler) enrollFreeCourse(writer http.ResponseWriter, request *http.Request) {
	identifier, requestID := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !courseIdentifierPattern.MatchString(identifier) || !validUUID(requestID) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The course and Idempotency-Key identifiers must be valid.")
		return
	}
	decoder := json.NewDecoder(io.LimitReader(request.Body, 1024))
	decoder.DisallowUnknownFields()
	var payload struct{}
	if err := decoder.Decode(&payload); err != nil {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The free enrollment payload must be an empty JSON object.")
		return
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		writeAPIError(writer, http.StatusUnprocessableEntity, "validation_failed", "The free enrollment payload must contain one JSON object.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.EnrollFreeCourse(request.Context(), principal.ID, identifier, requestID)
	if handler.writeFreeEnrollmentError(writer, request, err) {
		return
	}
	writeAPIJSON(writer, http.StatusCreated, apiEnvelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *DeliveryHandler) writeFreeEnrollmentError(writer http.ResponseWriter, request *http.Request, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrNotFound):
		writeAPIError(writer, http.StatusNotFound, "course_not_found", "The course is unavailable.")
	case errors.Is(err, ErrEnrollmentOwner):
		writeAPIError(writer, http.StatusUnprocessableEntity, "course_owner_enrollment_invalid", "You cannot enroll in a course you own or teach.")
	case errors.Is(err, ErrEnrollmentExists):
		writeAPIError(writer, http.StatusConflict, "course_already_enrolled", "You already have active access to this course.")
	case errors.Is(err, ErrFreeEnrollmentPaid):
		writeAPIError(writer, http.StatusUnprocessableEntity, "course_payment_required", "This course is not available for free enrollment.")
	case errors.Is(err, ErrFreeEnrollmentClosed):
		writeAPIError(writer, http.StatusConflict, "course_enrollment_closed", "Enrollment for this live course is closed.")
	case errors.Is(err, ErrFreeEnrollmentCapacity):
		writeAPIError(writer, http.StatusConflict, "course_capacity_reached", "This course has reached its enrollment capacity.")
	case errors.Is(err, ErrFreeEnrollmentRequired):
		writeAPIError(writer, http.StatusConflict, "course_prerequisite_required", "Complete the required course access before enrolling.")
	case errors.Is(err, ErrEnrollmentIdempotency):
		writeAPIError(writer, http.StatusConflict, "idempotency_conflict", "This Idempotency-Key was already used with another request.")
	default:
		handler.internalError(writer, request, "enroll in free course", err)
	}
	return true
}
