package impact

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

const impactPermission = "panel_professional_impact"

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

type createGoalInput struct {
	GoalType          string   `json:"goal_type"`
	Title             string   `json:"title"`
	Description       string   `json:"description"`
	TargetRole        string   `json:"target_role"`
	TargetCountry     string   `json:"target_country"`
	WorkArrangement   string   `json:"work_arrangement"`
	PreferredLanguage string   `json:"preferred_language"`
	Strategy          string   `json:"strategy"`
	WeeklyHours       int      `json:"weekly_hours"`
	BudgetMinor       *int64   `json:"budget_minor"`
	Currency          string   `json:"currency"`
	TargetDate        string   `json:"target_date"`
	SkillIDs          []string `json:"skill_ids"`
	InsightsEnabled   *bool    `json:"insights_enabled"`
}

type stepInput struct {
	Status     string `json:"status"`
	EvidenceID string `json:"evidence_id"`
}
type outcomeInput struct {
	OutcomeType string `json:"outcome_type"`
	Title       string `json:"title"`
	Description string `json:"description"`
	OccurredAt  string `json:"occurred_at"`
}

func NewHandler(repository Repository, auth *identity.Middleware, logger *slog.Logger) *Handler {
	return &Handler{repository: repository, auth: auth, logger: logger}
}

func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	read := func(next http.HandlerFunc) http.Handler {
		return handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission(impactPermission, next)))
	}
	mutate := func(next http.HandlerFunc) http.Handler {
		return handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission(impactPermission, next)))
	}
	mux.Handle("GET /api/v3/me/impact/goals", read(handler.list))
	mux.Handle("POST /api/v3/me/impact/goals", mutate(handler.createGoal))
	mux.Handle("GET /api/v3/me/impact/goals/{goalID}", read(handler.showGoal))
	mux.Handle("POST /api/v3/me/impact/goals/{goalID}/paths", mutate(handler.regeneratePath))
	mux.Handle("PATCH /api/v3/me/impact/paths/{pathID}/steps/{stepID}", mutate(handler.updateStep))
	mux.Handle("POST /api/v3/me/impact/goals/{goalID}/outcomes", mutate(handler.addOutcome))
}

func (handler *Handler) list(writer http.ResponseWriter, request *http.Request) {
	principal, _ := identity.PrincipalFromContext(request.Context())
	workspace, err := handler.repository.LoadWorkspace(request.Context(), principal.ID, requestLocale(request), positive(request.URL.Query().Get("page")), positive(request.URL.Query().Get("per_page")))
	if err != nil {
		handler.internal(writer, request, "list impact goals", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: workspace, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) showGoal(writer http.ResponseWriter, request *http.Request) {
	goalID, ok := identifier(writer, request.PathValue("goalID"))
	if !ok {
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	goal, err := handler.repository.FindGoal(request.Context(), principal.ID, goalID, requestLocale(request))
	if handler.repositoryError(writer, request, "show impact goal", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: goal, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) createGoal(writer http.ResponseWriter, request *http.Request) {
	key, ok := idempotency(writer, request)
	if !ok {
		return
	}
	var input createGoalInput
	if !decode(writer, request, 32*1024, &input) {
		return
	}
	normalizeGoal(&input)
	if !validGoal(input) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Goal fields are invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.CreateGoal(request.Context(), CreateGoalCommand{ActorID: principal.ID, IdempotencyKey: key, Locale: requestLocale(request), GoalType: input.GoalType, Title: input.Title, Description: input.Description, TargetRole: input.TargetRole, TargetCountry: input.TargetCountry, WorkArrangement: input.WorkArrangement, PreferredLanguage: input.PreferredLanguage, Strategy: input.Strategy, WeeklyHours: input.WeeklyHours, BudgetMinor: input.BudgetMinor, Currency: input.Currency, TargetDate: input.TargetDate, SkillIDs: input.SkillIDs, InsightsEnabled: *input.InsightsEnabled})
	if handler.repositoryError(writer, request, "create impact goal", err) {
		return
	}
	status := http.StatusCreated
	if result.Reused {
		status = http.StatusOK
	}
	writeJSON(writer, status, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) regeneratePath(writer http.ResponseWriter, request *http.Request) {
	key, ok := idempotency(writer, request)
	if !ok {
		return
	}
	goalID, ok := identifier(writer, request.PathValue("goalID"))
	if !ok {
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.RegeneratePath(request.Context(), principal.ID, goalID, key, requestLocale(request))
	if handler.repositoryError(writer, request, "regenerate impact path", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) updateStep(writer http.ResponseWriter, request *http.Request) {
	key, ok := idempotency(writer, request)
	if !ok {
		return
	}
	pathID, ok := identifier(writer, request.PathValue("pathID"))
	if !ok {
		return
	}
	stepID, ok := identifier(writer, request.PathValue("stepID"))
	if !ok {
		return
	}
	var input stepInput
	if !decode(writer, request, 8*1024, &input) {
		return
	}
	input.Status = strings.TrimSpace(input.Status)
	input.EvidenceID = strings.TrimSpace(input.EvidenceID)
	if !oneOf(input.Status, "pending", "in_progress", "completed", "skipped") || (input.EvidenceID != "" && !validUUID(input.EvidenceID)) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Step fields are invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.UpdateStep(request.Context(), StepUpdateCommand{ActorID: principal.ID, IdempotencyKey: key, PathID: pathID, StepID: stepID, Status: input.Status, EvidenceID: input.EvidenceID, Locale: requestLocale(request)})
	if handler.repositoryError(writer, request, "update impact step", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) addOutcome(writer http.ResponseWriter, request *http.Request) {
	key, ok := idempotency(writer, request)
	if !ok {
		return
	}
	goalID, ok := identifier(writer, request.PathValue("goalID"))
	if !ok {
		return
	}
	var input outcomeInput
	if !decode(writer, request, 16*1024, &input) {
		return
	}
	input.OutcomeType = strings.TrimSpace(input.OutcomeType)
	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)
	input.OccurredAt = strings.TrimSpace(input.OccurredAt)
	if !validOutcome(input) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Outcome fields are invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.AddOutcome(request.Context(), OutcomeCommand{ActorID: principal.ID, IdempotencyKey: key, GoalID: goalID, OutcomeType: input.OutcomeType, Title: input.Title, Description: input.Description, OccurredAt: input.OccurredAt, Locale: requestLocale(request)})
	if handler.repositoryError(writer, request, "create professional outcome", err) {
		return
	}
	status := http.StatusCreated
	if result.Reused {
		status = http.StatusOK
	}
	writeJSON(writer, status, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func normalizeGoal(input *createGoalInput) {
	input.GoalType = strings.TrimSpace(input.GoalType)
	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)
	input.TargetRole = strings.TrimSpace(input.TargetRole)
	input.TargetCountry = strings.ToUpper(strings.TrimSpace(input.TargetCountry))
	input.WorkArrangement = strings.TrimSpace(input.WorkArrangement)
	input.PreferredLanguage = strings.ToLower(strings.TrimSpace(input.PreferredLanguage))
	input.Strategy = strings.TrimSpace(input.Strategy)
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	input.TargetDate = strings.TrimSpace(input.TargetDate)
	for index := range input.SkillIDs {
		input.SkillIDs[index] = strings.TrimSpace(input.SkillIDs[index])
	}
}
func validGoal(input createGoalInput) bool {
	if !oneOf(input.GoalType, "career_job", "freelance", "promotion", "entrepreneurship", "research", "career_change", "other") || !length(input.Title, 1, 180) || !length(input.Description, 0, 3000) || !length(input.TargetRole, 0, 180) || !oneOf(input.WorkArrangement, "any", "on_site", "remote", "hybrid") || !oneOf(input.Strategy, "fastest", "affordable", "flexible", "local_opportunity", "remote") || input.WeeklyHours < 1 || input.WeeklyHours > 80 || input.InsightsEnabled == nil {
		return false
	}
	if input.TargetCountry != "" && (len(input.TargetCountry) != 2 || input.TargetCountry[0] < 'A' || input.TargetCountry[0] > 'Z' || input.TargetCountry[1] < 'A' || input.TargetCountry[1] > 'Z') {
		return false
	}
	if len(input.PreferredLanguage) < 2 || len(input.PreferredLanguage) > 12 || len(input.Currency) != 3 {
		return false
	}
	if input.BudgetMinor != nil && *input.BudgetMinor < 0 {
		return false
	}
	if len(input.SkillIDs) < 1 || len(input.SkillIDs) > 20 {
		return false
	}
	seen := map[string]bool{}
	for _, id := range input.SkillIDs {
		if !validUUID(id) || seen[id] {
			return false
		}
		seen[id] = true
	}
	if input.TargetDate != "" {
		value, err := time.Parse("2006-01-02", input.TargetDate)
		if err != nil || value.Before(time.Now().UTC().Truncate(24*time.Hour)) {
			return false
		}
	}
	return true
}
func validOutcome(input outcomeInput) bool {
	if !oneOf(input.OutcomeType, "skill_demonstrated", "project_completed", "credential_earned", "interview", "mission_signed", "employment", "promotion", "research_published", "startup_launched", "startup_milestone", "other") || !length(input.Title, 1, 255) || !length(input.Description, 0, 3000) {
		return false
	}
	value, err := time.Parse("2006-01-02", input.OccurredAt)
	return err == nil && !value.After(time.Now().UTC().Add(24*time.Hour))
}

func (handler *Handler) repositoryError(writer http.ResponseWriter, request *http.Request, operation string, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrNotFound):
		writeError(writer, http.StatusNotFound, "impact_not_found", "Impact resource not found.")
	case errors.Is(err, ErrInvalidEvidence):
		writeError(writer, http.StatusForbidden, "evidence_forbidden", "The selected evidence does not belong to this account.")
	case errors.Is(err, ErrIdempotencyConflict):
		writeError(writer, http.StatusConflict, "idempotency_conflict", "This idempotency key was already used for another request.")
	case errors.Is(err, ErrLockedPath):
		writeError(writer, http.StatusConflict, "impact_path_locked", "This path can no longer be changed.")
	default:
		handler.internal(writer, request, operation, err)
	}
	return true
}
func (handler *Handler) internal(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "method", request.Method, "path", request.URL.Path)
	writeError(writer, http.StatusInternalServerError, "internal_error", "An unexpected error occurred.")
}
func identifier(writer http.ResponseWriter, value string) (string, bool) {
	value = strings.TrimSpace(value)
	if !validUUID(value) {
		writeError(writer, http.StatusNotFound, "impact_not_found", "Impact resource not found.")
		return "", false
	}
	return value, true
}
func idempotency(writer http.ResponseWriter, request *http.Request) (string, bool) {
	value := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !validUUID(value) {
		writeError(writer, http.StatusUnprocessableEntity, "idempotency_key_required", "A UUID idempotency key is required.")
		return "", false
	}
	return value, true
}
func validUUID(value string) bool { _, err := uuid.Parse(value); return err == nil }
func oneOf(value string, allowed ...string) bool {
	for _, candidate := range allowed {
		if value == candidate {
			return true
		}
	}
	return false
}
func length(value string, min, max int) bool {
	size := utf8.RuneCountInString(value)
	return size >= min && size <= max
}
func positive(value string) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || parsed < 1 {
		return 0
	}
	return parsed
}
func requestLocale(request *http.Request) string {
	value := strings.ToLower(request.Header.Get("Accept-Language"))
	if strings.HasPrefix(value, "fr") {
		return "fr"
	}
	return "en"
}
func decode(writer http.ResponseWriter, request *http.Request, limit int64, destination any) bool {
	decoder := json.NewDecoder(io.LimitReader(request.Body, limit))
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
func writeError(writer http.ResponseWriter, status int, code, message string) {
	writeJSON(writer, status, envelope{Success: false, Error: map[string]string{"code": code, "message": message}, Meta: map[string]string{"api_version": "v3"}})
}
func writeJSON(writer http.ResponseWriter, status int, payload envelope) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
