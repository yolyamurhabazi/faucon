package meetingbookings

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

const reservationsPermission = "panel_meetings_my_reservation"
const requestsPermission = "panel_meetings_requests"

type Handler struct {
	repository Repository
	public     PublicRepository
	auth       *identity.Middleware
	logger     *slog.Logger
}

type envelope struct {
	Success bool `json:"success"`
	Data    any  `json:"data,omitempty"`
	Error   any  `json:"error,omitempty"`
	Meta    any  `json:"meta,omitempty"`
}

func NewHandler(repository Repository, auth *identity.Middleware, logger *slog.Logger) *Handler {
	public, _ := repository.(PublicRepository)
	return &Handler{repository: repository, public: public, auth: auth, logger: logger}
}

func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/v3/me/meeting-bookings/reservations", handler.read(reservationsPermission, ReservationsView))
	mux.Handle("GET /api/v3/me/meeting-bookings/requests", handler.read(requestsPermission, RequestsView))
	mux.Handle("GET /api/v3/me/meeting-bookings/reservations/{identifier}/access", handler.readAction(reservationsPermission, handler.access(ReservationsView)))
	mux.Handle("GET /api/v3/me/meeting-bookings/requests/{identifier}/access", handler.readAction(requestsPermission, handler.access(RequestsView)))
	mux.Handle("PUT /api/v3/me/meeting-bookings/requests/{identifier}/access", handler.mutation(requestsPermission, handler.configureAccess))
	mux.Handle("POST /api/v3/me/meeting-bookings/reservations/{identifier}/finish", handler.mutation(reservationsPermission, handler.finish(ReservationsView)))
	mux.Handle("POST /api/v3/me/meeting-bookings/requests/{identifier}/finish", handler.mutation(requestsPermission, handler.finish(RequestsView)))
	if handler.public != nil {
		availability := http.Handler(http.HandlerFunc(handler.availability))
		if handler.auth != nil {
			availability = handler.auth.OptionalSession(availability)
		}
		mux.Handle("GET /api/v3/instructors/{username}/meetings", availability)
		reserve := http.Handler(http.HandlerFunc(handler.reserve))
		if handler.auth != nil {
			reserve = handler.auth.RequireMutation(identity.RequireVerified(reserve))
		}
		mux.Handle("POST /api/v3/instructors/{username}/meeting-bookings", reserve)
	}
}

func (handler *Handler) availability(writer http.ResponseWriter, request *http.Request) {
	username := strings.TrimSpace(request.PathValue("username"))
	if username == "" || utf8.RuneCountInString(username) > 80 {
		writeLifecycleError(writer, http.StatusUnprocessableEntity, "validation_failed", "The instructor username is invalid.")
		return
	}
	viewerID := ""
	if principal, ok := identity.PrincipalFromContext(request.Context()); ok {
		viewerID = principal.ID
	}
	result, err := handler.public.Availability(request.Context(), PublicAvailabilityQuery{Username: username, ViewerID: viewerID, Date: dateValue(request.URL.Query().Get("date"))})
	if errors.Is(err, ErrInstructorNotFound) {
		writeLifecycleError(writer, http.StatusNotFound, "instructor_not_found", "This instructor does not offer public meetings.")
		return
	}
	if err != nil {
		handler.logger.Error("load public meeting availability", "error", err, "username", username)
		writeLifecycleError(writer, http.StatusInternalServerError, "internal_error", "Meeting availability is temporarily unavailable.")
		return
	}
	writer.Header().Set("Cache-Control", "private, no-store")
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) reserve(writer http.ResponseWriter, request *http.Request) {
	username := strings.TrimSpace(request.PathValue("username"))
	key, ok := bookingIdempotencyKey(writer, request)
	if !ok {
		return
	}
	var input struct {
		SlotID           string `json:"slot_public_id"`
		Date             string `json:"date"`
		MeetingType      string `json:"meeting_type"`
		ParticipantCount int    `json:"participant_count"`
		Description      string `json:"description"`
	}
	if !decodeBookingJSON(writer, request, &input) {
		return
	}
	input.SlotID = strings.TrimSpace(input.SlotID)
	input.Date = strings.TrimSpace(input.Date)
	input.MeetingType = strings.ToLower(strings.TrimSpace(input.MeetingType))
	input.Description = strings.TrimSpace(input.Description)
	if username == "" || utf8.RuneCountInString(username) > 80 || !uuidPatternMeeting.MatchString(input.SlotID) || dateValue(input.Date) == "" || (input.MeetingType != "online" && input.MeetingType != "in_person") || input.ParticipantCount < 1 || input.ParticipantCount > 100 || utf8.RuneCountInString(input.Description) > 2000 {
		writeLifecycleError(writer, http.StatusUnprocessableEntity, "validation_failed", "Choose a valid date, time, meeting type and participant count.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.public.Reserve(request.Context(), ReserveCommand{ActorID: principal.ID, Username: username, SlotID: input.SlotID, Date: input.Date, MeetingType: input.MeetingType, ParticipantCount: input.ParticipantCount, Description: input.Description, IdempotencyKey: key})
	if handler.writePublicReservationError(writer, request, err) {
		return
	}
	status := http.StatusCreated
	if result.Reused {
		status = http.StatusOK
	}
	writeJSON(writer, status, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

var uuidPatternMeeting = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-5][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$`)

func (handler *Handler) writePublicReservationError(writer http.ResponseWriter, request *http.Request, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, ErrInstructorNotFound):
		writeLifecycleError(writer, http.StatusNotFound, "instructor_not_found", "This instructor does not offer public meetings.")
	case errors.Is(err, ErrMeetingOwner):
		writeLifecycleError(writer, http.StatusUnprocessableEntity, "meeting_owner_booking_invalid", "You cannot book your own meeting.")
	case errors.Is(err, ErrMeetingBlocked):
		writeLifecycleError(writer, http.StatusForbidden, "meeting_interaction_blocked", "This meeting cannot be booked.")
	case errors.Is(err, ErrSlotUnavailable):
		writeLifecycleError(writer, http.StatusConflict, "meeting_slot_unavailable", "This time is no longer available.")
	case errors.Is(err, ErrParticipantCount):
		writeLifecycleError(writer, http.StatusUnprocessableEntity, "participant_count_invalid", "The participant count is not allowed for this meeting.")
	case errors.Is(err, ErrMeetingUnavailable):
		writeLifecycleError(writer, http.StatusConflict, "meeting_type_unavailable", "This meeting type is unavailable for the selected time.")
	case errors.Is(err, ErrIdempotencyConflict):
		writeLifecycleError(writer, http.StatusConflict, "idempotency_conflict", "This idempotency key was already used with another request.")
	default:
		handler.logger.Error("reserve public meeting", "error", err, "path", request.URL.Path)
		writeLifecycleError(writer, http.StatusInternalServerError, "internal_error", "The meeting could not be reserved.")
	}
	return true
}

func (handler *Handler) read(permission, view string) http.Handler {
	next := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) { handler.list(writer, request, view) })
	if handler.auth == nil {
		return next
	}
	return handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission(permission, next)))
}

func (handler *Handler) readAction(permission string, next http.HandlerFunc) http.Handler {
	if handler.auth == nil {
		return next
	}
	return handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission(permission, next)))
}

func (handler *Handler) mutation(permission string, next http.HandlerFunc) http.Handler {
	if handler.auth == nil {
		return next
	}
	return handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission(permission, next)))
}

func (handler *Handler) list(writer http.ResponseWriter, request *http.Request, view string) {
	principal, _ := identity.PrincipalFromContext(request.Context())
	values := request.URL.Query()
	workspace, err := handler.repository.List(request.Context(), Query{
		AccountID:   principal.ID,
		View:        view,
		Search:      bounded(values.Get("search"), 100),
		Status:      enum(values.Get("status"), "pending", "open", "finished", "canceled"),
		MeetingType: enum(values.Get("meeting_type"), "online", "in_person"),
		From:        dateValue(values.Get("from")),
		To:          dateValue(values.Get("to")),
		Page:        positiveInteger(values.Get("page")),
		PerPage:     positiveInteger(values.Get("per_page")),
	})
	if err != nil {
		handler.logger.Error("load meeting bookings", "view", view, "error", err, "request_id", request.Header.Get("X-Request-ID"))
		writeJSON(writer, http.StatusInternalServerError, envelope{Success: false, Error: map[string]string{"code": "internal_error", "message": "Meeting bookings are temporarily unavailable."}})
		return
	}
	writer.Header().Set("Cache-Control", "private, no-store")
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: workspace, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) access(view string) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		identifier, ok := bookingIdentifier(writer, request)
		if !ok {
			return
		}
		principal, _ := identity.PrincipalFromContext(request.Context())
		details, err := handler.repository.Access(request.Context(), principal.ID, identifier, view)
		if handler.writeLifecycleError(writer, request, "read meeting access", err) {
			return
		}
		writeJSON(writer, http.StatusOK, envelope{Success: true, Data: details, Meta: map[string]string{"api_version": "v3"}})
	}
}

type accessInput struct {
	Link     string `json:"link"`
	Password string `json:"password"`
}

func (handler *Handler) configureAccess(writer http.ResponseWriter, request *http.Request) {
	identifier, ok := bookingIdentifier(writer, request)
	if !ok {
		return
	}
	key, ok := bookingIdempotencyKey(writer, request)
	if !ok {
		return
	}
	var input accessInput
	if !decodeBookingJSON(writer, request, &input) {
		return
	}
	input.Link, input.Password = strings.TrimSpace(input.Link), strings.TrimSpace(input.Password)
	if !validMeetingAccessURL(input.Link) || utf8.RuneCountInString(input.Link) > 2048 || utf8.RuneCountInString(input.Password) > 200 {
		writeLifecycleError(writer, http.StatusUnprocessableEntity, "validation_failed", "A secure meeting link and an optional password of at most 200 characters are required.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.ConfigureAccess(request.Context(), ConfigureAccessCommand{ActorID: principal.ID, BookingID: identifier, IdempotencyKey: key, Link: input.Link, Password: input.Password})
	if handler.writeLifecycleError(writer, request, "configure meeting access", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) finish(view string) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		identifier, ok := bookingIdentifier(writer, request)
		if !ok {
			return
		}
		key, ok := bookingIdempotencyKey(writer, request)
		if !ok {
			return
		}
		if !decodeEmptyBookingJSON(writer, request) {
			return
		}
		principal, _ := identity.PrincipalFromContext(request.Context())
		result, err := handler.repository.Finish(request.Context(), FinishCommand{ActorID: principal.ID, BookingID: identifier, View: view, IdempotencyKey: key})
		if handler.writeLifecycleError(writer, request, "finish meeting", err) {
			return
		}
		writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
	}
}

func bookingIdentifier(writer http.ResponseWriter, request *http.Request) (string, bool) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if _, err := uuid.Parse(identifier); err != nil {
		writeLifecycleError(writer, http.StatusUnprocessableEntity, "validation_failed", "The booking identifier is invalid.")
		return "", false
	}
	return identifier, true
}

func bookingIdempotencyKey(writer http.ResponseWriter, request *http.Request) (string, bool) {
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if _, err := uuid.Parse(key); err != nil {
		writeLifecycleError(writer, http.StatusUnprocessableEntity, "idempotency_key_required", "A UUID idempotency key is required.")
		return "", false
	}
	return key, true
}

func decodeBookingJSON(writer http.ResponseWriter, request *http.Request, destination any) bool {
	decoder := json.NewDecoder(io.LimitReader(request.Body, 32*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeLifecycleError(writer, http.StatusUnprocessableEntity, "validation_failed", "The request payload is invalid.")
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		writeLifecycleError(writer, http.StatusUnprocessableEntity, "validation_failed", "The request payload must contain one JSON object.")
		return false
	}
	return true
}

func decodeEmptyBookingJSON(writer http.ResponseWriter, request *http.Request) bool {
	var input map[string]any
	if !decodeBookingJSON(writer, request, &input) {
		return false
	}
	if len(input) != 0 {
		writeLifecycleError(writer, http.StatusUnprocessableEntity, "validation_failed", "This action does not accept fields.")
		return false
	}
	return true
}

func validMeetingAccessURL(value string) bool {
	parsed, err := url.ParseRequestURI(value)
	if err != nil || parsed.Host == "" || parsed.User != nil {
		return false
	}
	if parsed.Scheme == "https" {
		return true
	}
	host := strings.ToLower(parsed.Hostname())
	return parsed.Scheme == "http" && (host == "localhost" || host == "127.0.0.1" || host == "::1")
}

func (handler *Handler) writeLifecycleError(writer http.ResponseWriter, request *http.Request, operation string, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, ErrBookingNotFound):
		writeLifecycleError(writer, http.StatusNotFound, "booking_not_found", "The meeting booking was not found.")
	case errors.Is(err, ErrAccessUnavailable):
		writeLifecycleError(writer, http.StatusConflict, "access_unavailable", "Online access is not available for this meeting.")
	case errors.Is(err, ErrInvalidTransition):
		writeLifecycleError(writer, http.StatusConflict, "invalid_transition", "The meeting status does not allow this action.")
	case errors.Is(err, ErrIdempotencyConflict):
		writeLifecycleError(writer, http.StatusConflict, "idempotency_conflict", "This idempotency key was already used with another request.")
	default:
		handler.logger.Error(operation, "error", err, "method", request.Method, "path", request.URL.Path)
		writeLifecycleError(writer, http.StatusInternalServerError, "internal_error", "An unexpected error occurred.")
	}
	return true
}

func writeLifecycleError(writer http.ResponseWriter, status int, code, message string) {
	writeJSON(writer, status, envelope{Success: false, Error: map[string]string{"code": code, "message": message}, Meta: map[string]string{"api_version": "v3"}})
}

func enum(value string, allowed ...string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	for _, candidate := range allowed {
		if value == candidate {
			return value
		}
	}
	return ""
}

func dateValue(value string) string {
	value = strings.TrimSpace(value)
	if _, err := time.Parse("2006-01-02", value); err != nil {
		return ""
	}
	return value
}

func bounded(value string, maximum int) string {
	value = strings.TrimSpace(value)
	if len([]rune(value)) <= maximum {
		return value
	}
	return string([]rune(value)[:maximum])
}

func positiveInteger(value string) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || parsed < 1 {
		return 0
	}
	return parsed
}

func writeJSON(writer http.ResponseWriter, status int, payload envelope) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
