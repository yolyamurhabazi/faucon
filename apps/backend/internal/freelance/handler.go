package freelance

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

const (
	workspacePermission = "panel_freelance"
	missionsPermission  = "panel_freelance_missions"
	servicesPermission  = "panel_freelance_services"
	proposalsPermission = "panel_freelance_proposals"
	contractsPermission = "panel_freelance_contracts"
)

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

func NewHandler(repository Repository, auth *identity.Middleware, logger *slog.Logger) *Handler {
	return &Handler{repository: repository, auth: auth, logger: logger}
}

func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	read := func(next http.HandlerFunc) http.Handler {
		return handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission(workspacePermission, next)))
	}
	mutation := func(permission string, next http.HandlerFunc) http.Handler {
		return handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission(permission, next)))
	}
	mux.Handle("GET /api/v3/me/freelance", read(handler.workspace))
	mux.Handle("POST /api/v3/me/freelance/missions", mutation(missionsPermission, handler.createMission))
	mux.Handle("POST /api/v3/me/freelance/services", mutation(servicesPermission, handler.createService))
	mux.Handle("POST /api/v3/me/freelance/missions/{mission}/proposals", mutation(proposalsPermission, handler.submitProposal))
	mux.Handle("POST /api/v3/me/freelance/proposals/{proposal}/accept", mutation(contractsPermission, handler.acceptProposal))
	mux.Handle("POST /api/v3/me/freelance/contracts/{contract}/accept", mutation(contractsPermission, handler.acceptContract))
	mux.Handle("POST /api/v3/me/freelance/contracts/{contract}/milestones", mutation(contractsPermission, handler.createMilestone))
	mux.Handle("POST /api/v3/me/freelance/contracts/{contract}/milestones/{milestone}/submit", mutation(contractsPermission, handler.submitMilestone))
	mux.Handle("POST /api/v3/me/freelance/contracts/{contract}/milestones/{milestone}/review", mutation(contractsPermission, handler.reviewMilestone))
}

func (handler *Handler) workspace(writer http.ResponseWriter, request *http.Request) {
	principal, _ := identity.PrincipalFromContext(request.Context())
	workspace, err := handler.repository.Workspace(request.Context(), principal.ID, positive(request.URL.Query().Get("page")), positive(request.URL.Query().Get("per_page")))
	if err != nil {
		handler.internalError(writer, request, "load freelance workspace", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: workspace, Meta: map[string]string{"api_version": "v3"}})
}

type missionInput struct {
	Title, Description, Currency, BudgetType, Deadline, Visibility string
	BudgetMinMinor                                                 *int64 `json:"budget_min_minor"`
	BudgetMaxMinor                                                 *int64 `json:"budget_max_minor"`
}

func (input *missionInput) UnmarshalJSON(raw []byte) error {
	type wire struct {
		Title          string `json:"title"`
		Description    string `json:"description"`
		Currency       string `json:"currency"`
		BudgetType     string `json:"budget_type"`
		Deadline       string `json:"deadline"`
		Visibility     string `json:"visibility"`
		BudgetMinMinor *int64 `json:"budget_min_minor"`
		BudgetMaxMinor *int64 `json:"budget_max_minor"`
	}
	var value wire
	if err := json.Unmarshal(raw, &value); err != nil {
		return err
	}
	input.Title, input.Description, input.Currency, input.BudgetType, input.Deadline, input.Visibility = value.Title, value.Description, value.Currency, value.BudgetType, value.Deadline, value.Visibility
	input.BudgetMinMinor, input.BudgetMaxMinor = value.BudgetMinMinor, value.BudgetMaxMinor
	return nil
}

func (handler *Handler) createMission(writer http.ResponseWriter, request *http.Request) {
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	var input missionInput
	if !decodeJSON(writer, request, 48*1024, &input) {
		return
	}
	input.Title, input.Description, input.Currency = strings.TrimSpace(input.Title), strings.TrimSpace(input.Description), strings.ToUpper(strings.TrimSpace(input.Currency))
	input.BudgetType, input.Deadline, input.Visibility = strings.TrimSpace(input.BudgetType), strings.TrimSpace(input.Deadline), strings.TrimSpace(input.Visibility)
	if !validMission(input) {
		invalid(writer, "Mission fields are invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.CreateMission(request.Context(), MissionCommand{ActorID: principal.ID, IdempotencyKey: key, Title: input.Title, Description: input.Description, Currency: input.Currency, BudgetType: input.BudgetType, Deadline: input.Deadline, Visibility: input.Visibility, BudgetMinMinor: input.BudgetMinMinor, BudgetMaxMinor: input.BudgetMaxMinor})
	handler.finishMutation(writer, request, result, err)
}

type serviceInput struct {
	Title              string   `json:"title"`
	Description        string   `json:"description"`
	CoverPath          string   `json:"cover_path"`
	Tier               string   `json:"tier"`
	PackageTitle       string   `json:"package_title"`
	PackageDescription string   `json:"package_description"`
	PriceMinor         int64    `json:"price_minor"`
	Currency           string   `json:"currency"`
	DeliveryDays       int      `json:"delivery_days"`
	Revisions          int      `json:"revisions"`
	Deliverables       []string `json:"deliverables"`
}

func (handler *Handler) createService(writer http.ResponseWriter, request *http.Request) {
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	var input serviceInput
	if !decodeJSON(writer, request, 48*1024, &input) {
		return
	}
	input.Title, input.Description, input.CoverPath = strings.TrimSpace(input.Title), strings.TrimSpace(input.Description), strings.TrimSpace(input.CoverPath)
	input.Tier, input.PackageTitle, input.PackageDescription = strings.TrimSpace(input.Tier), strings.TrimSpace(input.PackageTitle), strings.TrimSpace(input.PackageDescription)
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	if !validService(input) {
		invalid(writer, "Service fields are invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.CreateService(request.Context(), ServiceCommand{ActorID: principal.ID, IdempotencyKey: key, Title: input.Title, Description: input.Description, CoverPath: input.CoverPath, Tier: input.Tier, PackageTitle: input.PackageTitle, PackageDescription: input.PackageDescription, PriceMinor: input.PriceMinor, Currency: input.Currency, DeliveryDays: input.DeliveryDays, Revisions: input.Revisions, Deliverables: cleanDeliverables(input.Deliverables)})
	handler.finishMutation(writer, request, result, err)
}

type proposalInput struct {
	AmountMinor  int64  `json:"amount_minor"`
	DeliveryDays int    `json:"delivery_days"`
	CoverLetter  string `json:"cover_letter"`
}

func (handler *Handler) submitProposal(writer http.ResponseWriter, request *http.Request) {
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	missionID, ok := publicID(writer, request.PathValue("mission"))
	if !ok {
		return
	}
	var input proposalInput
	if !decodeJSON(writer, request, 24*1024, &input) {
		return
	}
	input.CoverLetter = strings.TrimSpace(input.CoverLetter)
	if input.AmountMinor < 0 || input.AmountMinor > 999999999999 || input.DeliveryDays < 1 || input.DeliveryDays > 365 || !length(input.CoverLetter, 1, 10000) {
		invalid(writer, "Proposal fields are invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.UpsertProposal(request.Context(), ProposalCommand{ActorID: principal.ID, IdempotencyKey: key, MissionID: missionID, AmountMinor: input.AmountMinor, DeliveryDays: input.DeliveryDays, CoverLetter: input.CoverLetter})
	handler.finishMutation(writer, request, result, err)
}

func (handler *Handler) acceptProposal(writer http.ResponseWriter, request *http.Request) {
	handler.resourceMutation(writer, request, "proposal", handler.repository.AcceptProposal)
}
func (handler *Handler) acceptContract(writer http.ResponseWriter, request *http.Request) {
	handler.resourceMutation(writer, request, "contract", handler.repository.AcceptContract)
}

type milestoneInput struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	AmountMinor int64  `json:"amount_minor"`
	DueDate     string `json:"due_date"`
}

func (handler *Handler) createMilestone(writer http.ResponseWriter, request *http.Request) {
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	contractID, ok := publicID(writer, request.PathValue("contract"))
	if !ok {
		return
	}
	var input milestoneInput
	if !decodeJSON(writer, request, 24*1024, &input) {
		return
	}
	input.Title, input.Description, input.DueDate = strings.TrimSpace(input.Title), strings.TrimSpace(input.Description), strings.TrimSpace(input.DueDate)
	if !length(input.Title, 1, 160) || !length(input.Description, 0, 5000) || input.AmountMinor < 1 || input.AmountMinor > 999999999999 || !validDate(input.DueDate, false) {
		invalid(writer, "Milestone fields are invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.CreateMilestone(request.Context(), MilestoneCommand{ActorID: principal.ID, IdempotencyKey: key, ContractID: contractID, Title: input.Title, Description: input.Description, AmountMinor: input.AmountMinor, DueDate: input.DueDate})
	handler.finishMutation(writer, request, result, err)
}

type submitInput struct {
	DeliveryNote string `json:"delivery_note"`
	DeliveryURL  string `json:"delivery_url"`
}

func (handler *Handler) submitMilestone(writer http.ResponseWriter, request *http.Request) {
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	contractID, ok := publicID(writer, request.PathValue("contract"))
	if !ok {
		return
	}
	milestoneID, ok := publicID(writer, request.PathValue("milestone"))
	if !ok {
		return
	}
	var input submitInput
	if !decodeJSON(writer, request, 24*1024, &input) {
		return
	}
	input.DeliveryNote, input.DeliveryURL = strings.TrimSpace(input.DeliveryNote), strings.TrimSpace(input.DeliveryURL)
	if !length(input.DeliveryNote, 1, 10000) || !safeHTTPURL(input.DeliveryURL, 1000) {
		invalid(writer, "Delivery fields are invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.SubmitMilestone(request.Context(), SubmitCommand{ActorID: principal.ID, IdempotencyKey: key, ContractID: contractID, MilestoneID: milestoneID, DeliveryNote: input.DeliveryNote, DeliveryURL: input.DeliveryURL})
	handler.finishMutation(writer, request, result, err)
}

type reviewInput struct {
	Action string `json:"action"`
	Note   string `json:"note"`
}

func (handler *Handler) reviewMilestone(writer http.ResponseWriter, request *http.Request) {
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	contractID, ok := publicID(writer, request.PathValue("contract"))
	if !ok {
		return
	}
	milestoneID, ok := publicID(writer, request.PathValue("milestone"))
	if !ok {
		return
	}
	var input reviewInput
	if !decodeJSON(writer, request, 12*1024, &input) {
		return
	}
	input.Action, input.Note = strings.TrimSpace(input.Action), strings.TrimSpace(input.Note)
	if (input.Action != "approve" && input.Action != "request_revision") || !length(input.Note, 0, 5000) {
		invalid(writer, "Review fields are invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.ReviewMilestone(request.Context(), ReviewCommand{ActorID: principal.ID, IdempotencyKey: key, ContractID: contractID, MilestoneID: milestoneID, Action: input.Action, Note: input.Note})
	handler.finishMutation(writer, request, result, err)
}

func (handler *Handler) resourceMutation(writer http.ResponseWriter, request *http.Request, name string, operation func(context.Context, ResourceCommand) (MutationResult, error)) {
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	resourceID, ok := publicID(writer, request.PathValue(name))
	if !ok {
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := operation(request.Context(), ResourceCommand{ActorID: principal.ID, IdempotencyKey: key, ResourceID: resourceID})
	handler.finishMutation(writer, request, result, err)
}

func (handler *Handler) finishMutation(writer http.ResponseWriter, request *http.Request, result MutationResult, err error) {
	if err != nil {
		switch {
		case errors.Is(err, ErrNotFound):
			writeError(writer, http.StatusNotFound, "not_found", "The requested freelance resource was not found.")
		case errors.Is(err, ErrForbidden):
			writeError(writer, http.StatusForbidden, "forbidden", "This action is not allowed.")
		case errors.Is(err, ErrInvalidState):
			writeError(writer, http.StatusConflict, "invalid_state", "This action is no longer available.")
		case errors.Is(err, ErrIdempotencyConflict):
			writeError(writer, http.StatusConflict, "idempotency_conflict", "This idempotency key was already used for another action.")
		default:
			handler.internalError(writer, request, "freelance mutation", err)
		}
		return
	}
	status := http.StatusCreated
	if result.Reused {
		status = http.StatusOK
	}
	writeJSON(writer, status, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func validMission(input missionInput) bool {
	if !length(input.Title, 1, 160) || !length(input.Description, 1, 20000) || !validCurrency(input.Currency) {
		return false
	}
	if input.BudgetType != "fixed" && input.BudgetType != "hourly" && input.BudgetType != "negotiable" {
		return false
	}
	if input.Visibility != "public" && input.Visibility != "connections" && input.Visibility != "invited" {
		return false
	}
	if input.BudgetMinMinor != nil && (*input.BudgetMinMinor < 0 || *input.BudgetMinMinor > 999999999999) {
		return false
	}
	if input.BudgetMaxMinor != nil && (*input.BudgetMaxMinor < 0 || *input.BudgetMaxMinor > 999999999999) {
		return false
	}
	if input.BudgetMinMinor != nil && input.BudgetMaxMinor != nil && *input.BudgetMaxMinor < *input.BudgetMinMinor {
		return false
	}
	return validDate(input.Deadline, true)
}

func validService(input serviceInput) bool {
	if !length(input.Title, 1, 160) || !length(input.Description, 1, 20000) || !length(input.PackageTitle, 1, 120) || !length(input.PackageDescription, 0, 5000) || !validCurrency(input.Currency) {
		return false
	}
	if input.Tier != "basic" && input.Tier != "standard" && input.Tier != "premium" {
		return false
	}
	if input.PriceMinor < 0 || input.PriceMinor > 999999999999 || input.DeliveryDays < 1 || input.DeliveryDays > 365 || input.Revisions < 0 || input.Revisions > 99 || len(input.Deliverables) > 30 {
		return false
	}
	return safeCover(input.CoverPath)
}

func cleanDeliverables(values []string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if length(value, 1, 240) {
			result = append(result, value)
		}
	}
	return result
}
func validCurrency(value string) bool {
	if len(value) != 3 {
		return false
	}
	for _, character := range value {
		if character < 'A' || character > 'Z' {
			return false
		}
	}
	return true
}
func validDate(value string, future bool) bool {
	if value == "" {
		return true
	}
	date, err := time.Parse("2006-01-02", value)
	if err != nil {
		return false
	}
	return !future || date.After(time.Now().UTC().Truncate(24*time.Hour))
}
func length(value string, minimum, maximum int) bool {
	count := utf8.RuneCountInString(value)
	return count >= minimum && count <= maximum
}
func safeCover(value string) bool {
	if value == "" {
		return true
	}
	if strings.HasPrefix(value, "/") && !strings.Contains(value, "..") && !strings.ContainsAny(value, "\\\r\n\x00") {
		return true
	}
	return safeHTTPURL(value, 500)
}
func safeHTTPURL(value string, maximum int) bool {
	if value == "" {
		return true
	}
	if len(value) > maximum {
		return false
	}
	parsed, err := url.ParseRequestURI(value)
	return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Hostname() != "" && parsed.User == nil
}
func positive(value string) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || parsed < 1 {
		return 0
	}
	return parsed
}

func decodeJSON(writer http.ResponseWriter, request *http.Request, limit int64, target any) bool {
	decoder := json.NewDecoder(io.LimitReader(request.Body, limit))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		invalid(writer, "The request payload is invalid.")
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		invalid(writer, "The request payload must contain one JSON object.")
		return false
	}
	return true
}
func idempotencyKey(writer http.ResponseWriter, request *http.Request) (string, bool) {
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if _, err := uuid.Parse(key); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "idempotency_key_required", "A UUID idempotency key is required.")
		return "", false
	}
	return key, true
}
func publicID(writer http.ResponseWriter, value string) (string, bool) {
	parsed, err := uuid.Parse(strings.TrimSpace(value))
	if err != nil {
		writeError(writer, http.StatusNotFound, "not_found", "The requested freelance resource was not found.")
		return "", false
	}
	return parsed.String(), true
}
func invalid(writer http.ResponseWriter, message string) {
	writeError(writer, http.StatusUnprocessableEntity, "validation_failed", message)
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
