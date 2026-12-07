package meetingsettings

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

const settingsPermission = "panel_meetings_settings"

var currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)

type Handler struct {
	repository Repository
	auth       *identity.Middleware
	logger     *slog.Logger
}

type envelope struct {
	Success bool `json:"success"`
	Data    any  `json:"data,omitempty"`
	Error   any  `json:"error,omitempty"`
	Meta    any  `json:"meta,omitempty"`
}

type settingsInput struct {
	Enabled                  *bool  `json:"enabled"`
	Currency                 string `json:"currency"`
	OnlineAmountMinor        *int64 `json:"online_amount_minor"`
	DiscountPercent          *int   `json:"discount_percent"`
	InPerson                 bool   `json:"in_person"`
	InPersonAmountMinor      *int64 `json:"in_person_amount_minor"`
	GroupMeeting             bool   `json:"group_meeting"`
	OnlineGroupMinStudents   *int   `json:"online_group_min_students"`
	OnlineGroupMaxStudents   *int   `json:"online_group_max_students"`
	OnlineGroupAmountMinor   *int64 `json:"online_group_amount_minor"`
	InPersonGroupMinStudents *int   `json:"in_person_group_min_students"`
	InPersonGroupMaxStudents *int   `json:"in_person_group_max_students"`
	InPersonGroupAmountMinor *int64 `json:"in_person_group_amount_minor"`
	PackagesEnabled          bool   `json:"packages_enabled"`
}

type slotInput struct {
	Day         string `json:"day"`
	MeetingType string `json:"meeting_type"`
	StartTime   string `json:"start_time"`
	EndTime     string `json:"end_time"`
	Description string `json:"description"`
}

func NewHandler(repository Repository, auth *identity.Middleware, logger *slog.Logger) *Handler {
	return &Handler{repository: repository, auth: auth, logger: logger}
}

func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	read := handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission(settingsPermission, http.HandlerFunc(handler.show))))
	mutate := func(next http.HandlerFunc) http.Handler {
		return handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission(settingsPermission, next)))
	}
	mux.Handle("GET /api/v3/me/meeting-settings", read)
	mux.Handle("PATCH /api/v3/me/meeting-settings", mutate(handler.update))
	mux.Handle("POST /api/v3/me/meeting-settings/slots", mutate(handler.createSlot))
	mux.Handle("DELETE /api/v3/me/meeting-settings/slots/{identifier}", mutate(handler.deleteSlot))
}

func (handler *Handler) show(writer http.ResponseWriter, request *http.Request) {
	principal, _ := identity.PrincipalFromContext(request.Context())
	workspace, err := handler.repository.Get(request.Context(), principal.ID)
	if err != nil {
		handler.internalError(writer, request, "load meeting settings", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: workspace, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) update(writer http.ResponseWriter, request *http.Request) {
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	var input settingsInput
	if !decodeJSON(writer, request, &input) {
		return
	}
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	if validationMessage := validateSettings(input); validationMessage != "" {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", validationMessage)
		return
	}
	if !input.InPerson {
		input.InPersonAmountMinor, input.InPersonGroupMinStudents, input.InPersonGroupMaxStudents, input.InPersonGroupAmountMinor = nil, nil, nil, nil
	}
	if !input.GroupMeeting {
		input.OnlineGroupMinStudents, input.OnlineGroupMaxStudents, input.OnlineGroupAmountMinor = nil, nil, nil
		input.InPersonGroupMinStudents, input.InPersonGroupMaxStudents, input.InPersonGroupAmountMinor = nil, nil, nil
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Update(request.Context(), UpdateSettingsCommand{
		ActorID: principal.ID, IdempotencyKey: key, Enabled: *input.Enabled, Currency: input.Currency,
		OnlineAmountMinor: *input.OnlineAmountMinor, DiscountPercent: input.DiscountPercent, InPerson: input.InPerson,
		InPersonAmountMinor: input.InPersonAmountMinor, GroupMeeting: input.GroupMeeting,
		OnlineGroupMinStudents: input.OnlineGroupMinStudents, OnlineGroupMaxStudents: input.OnlineGroupMaxStudents,
		OnlineGroupAmountMinor: input.OnlineGroupAmountMinor, InPersonGroupMinStudents: input.InPersonGroupMinStudents,
		InPersonGroupMaxStudents: input.InPersonGroupMaxStudents, InPersonGroupAmountMinor: input.InPersonGroupAmountMinor,
		PackagesEnabled: input.PackagesEnabled,
	})
	if handler.writeMutationError(writer, request, "update meeting settings", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) createSlot(writer http.ResponseWriter, request *http.Request) {
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	var input slotInput
	if !decodeJSON(writer, request, &input) {
		return
	}
	input.Day, input.MeetingType = strings.ToLower(strings.TrimSpace(input.Day)), strings.ToLower(strings.TrimSpace(input.MeetingType))
	input.StartTime, input.EndTime, input.Description = strings.TrimSpace(input.StartTime), strings.TrimSpace(input.EndTime), strings.TrimSpace(input.Description)
	if !validDay(input.Day) || !validMeetingType(input.MeetingType) || !validTimeRange(input.StartTime, input.EndTime) || utf8.RuneCountInString(input.Description) > 500 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The availability slot is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.CreateSlot(request.Context(), CreateSlotCommand{ActorID: principal.ID, IdempotencyKey: key, Day: input.Day, MeetingType: input.MeetingType, StartTime: input.StartTime, EndTime: input.EndTime, Description: input.Description})
	if handler.writeMutationError(writer, request, "create meeting slot", err) {
		return
	}
	status := http.StatusCreated
	if result.Reused {
		status = http.StatusOK
	}
	writeJSON(writer, status, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) deleteSlot(writer http.ResponseWriter, request *http.Request) {
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if _, err := uuid.Parse(identifier); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The slot identifier is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.DeleteSlot(request.Context(), DeleteSlotCommand{ActorID: principal.ID, IdempotencyKey: key, SlotID: identifier})
	if handler.writeMutationError(writer, request, "delete meeting slot", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func validateSettings(input settingsInput) string {
	if input.Enabled == nil || input.OnlineAmountMinor == nil || *input.OnlineAmountMinor < 0 || !currencyPattern.MatchString(input.Currency) {
		return "Enabled, currency and a non-negative online amount are required."
	}
	if input.DiscountPercent != nil && (*input.DiscountPercent < 0 || *input.DiscountPercent > 100) {
		return "The discount must be between 0 and 100."
	}
	if input.InPerson && (input.InPersonAmountMinor == nil || *input.InPersonAmountMinor < 0) {
		return "A non-negative in-person amount is required."
	}
	if input.GroupMeeting && !validGroup(input.OnlineGroupMinStudents, input.OnlineGroupMaxStudents, input.OnlineGroupAmountMinor) {
		return "Online group limits and amount are invalid."
	}
	if input.InPerson && input.GroupMeeting && !validGroup(input.InPersonGroupMinStudents, input.InPersonGroupMaxStudents, input.InPersonGroupAmountMinor) {
		return "In-person group limits and amount are invalid."
	}
	return ""
}

func validGroup(minimum, maximum *int, amount *int64) bool {
	return minimum != nil && maximum != nil && amount != nil && *minimum > 0 && *maximum >= *minimum && *amount >= 0
}

func validDay(value string) bool {
	switch value {
	case "monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday":
		return true
	default:
		return false
	}
}

func validMeetingType(value string) bool {
	return value == "all" || value == "online" || value == "in_person"
}

func validTimeRange(startValue, endValue string) bool {
	start, startErr := time.Parse("15:04", startValue)
	end, endErr := time.Parse("15:04", endValue)
	return startErr == nil && endErr == nil && end.After(start)
}

func idempotencyKey(writer http.ResponseWriter, request *http.Request) (string, bool) {
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if _, err := uuid.Parse(key); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "idempotency_key_required", "A UUID idempotency key is required.")
		return "", false
	}
	return key, true
}

func decodeJSON(writer http.ResponseWriter, request *http.Request, destination any) bool {
	decoder := json.NewDecoder(io.LimitReader(request.Body, 32*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The request payload is invalid.")
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The request payload must contain one JSON object.")
		return false
	}
	return true
}

func (handler *Handler) writeMutationError(writer http.ResponseWriter, request *http.Request, operation string, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, ErrIdempotencyConflict):
		writeError(writer, http.StatusConflict, "idempotency_conflict", "This idempotency key was already used with another request.")
	case errors.Is(err, ErrNotConfigured):
		writeError(writer, http.StatusConflict, "meeting_settings_required", "Save the meeting settings before adding availability.")
	case errors.Is(err, ErrSlotNotFound):
		writeError(writer, http.StatusNotFound, "slot_not_found", "The availability slot was not found.")
	case errors.Is(err, ErrSlotConflict):
		writeError(writer, http.StatusConflict, "slot_conflict", "This availability overlaps an existing slot.")
	case errors.Is(err, ErrSlotBooked):
		writeError(writer, http.StatusConflict, "slot_booked", "A slot linked to a booking cannot be deleted.")
	default:
		handler.internalError(writer, request, operation, err)
	}
	return true
}

func (handler *Handler) internalError(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "method", request.Method, "path", request.URL.Path)
	writeError(writer, http.StatusInternalServerError, "internal_error", "An unexpected error occurred.")
}

func writeError(writer http.ResponseWriter, status int, code, message string) {
	writeJSON(writer, status, envelope{Success: false, Error: map[string]string{"code": code, "message": message}, Meta: map[string]string{"api_version": "v3"}})
}

func writeJSON(writer http.ResponseWriter, status int, payload envelope) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
