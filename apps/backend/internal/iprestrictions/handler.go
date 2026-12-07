package iprestrictions

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"lms.local/platform/internal/identity"
)

type Handler struct {
	repository Repository
	auth       *identity.Middleware
	guard      *Guard
	logger     *slog.Logger
}
type envelope struct {
	Success bool `json:"success"`
	Data    any  `json:"data,omitempty"`
	Error   any  `json:"error,omitempty"`
	Meta    any  `json:"meta,omitempty"`
}

func NewHandler(repository Repository, auth *identity.Middleware, guard *Guard, logger *slog.Logger) *Handler {
	return &Handler{repository: repository, auth: auth, guard: guard, logger: logger}
}
func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v3/access/check", handler.checkAccess)
	mux.Handle("GET /api/v3/admin/ip-restrictions", handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission("admin_user_ip_restriction_lists", http.HandlerFunc(handler.list)))))
	mux.Handle("POST /api/v3/admin/ip-restrictions", handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission("admin_user_ip_restriction_create", http.HandlerFunc(handler.create)))))
	mux.Handle("PATCH /api/v3/admin/ip-restrictions/{identifier}", handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission("admin_user_ip_restriction", http.HandlerFunc(handler.update)))))
	mux.Handle("DELETE /api/v3/admin/ip-restrictions/{identifier}", handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission("admin_user_ip_restriction_delete", http.HandlerFunc(handler.delete)))))
}

func (handler *Handler) checkAccess(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: map[string]bool{"allowed": true}, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) list(writer http.ResponseWriter, request *http.Request) {
	values := request.URL.Query()
	page, _ := strconv.Atoi(values.Get("page"))
	perPage, _ := strconv.Atoi(values.Get("per_page"))
	query := Query{Search: strings.TrimSpace(values.Get("search")), Type: strings.TrimSpace(values.Get("type")), Status: strings.TrimSpace(values.Get("status")), Page: page, PerPage: perPage}
	if utf8.RuneCountInString(query.Search) > 160 || !oneOf(query.Type, "", "full_ip", "ip_range", "country") || !oneOf(query.Status, "", "active", "inactive") || page < 0 || perPage < 0 || perPage > 100 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les filtres des restrictions sont invalides.")
		return
	}
	result, err := handler.repository.List(request.Context(), query)
	if err != nil {
		handler.internalError(writer, request, "list IP restrictions", err)
		return
	}
	client := handler.guard.Client(request)
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result.Items, Meta: map[string]any{"api_version": "v3", "pagination": result.Page, "country_enforcement": handler.guard.CountryEnabled(), "client_ip": client.Address.String(), "client_country": client.Country}})
}

func (handler *Handler) create(writer http.ResponseWriter, request *http.Request) {
	var input mutationInput
	if !decodeJSON(writer, request, &input) {
		return
	}
	input.Type = strings.ToLower(strings.TrimSpace(input.Type))
	normalized, ok := handler.validateMutation(writer, input)
	if !ok {
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	receipt, err := handler.repository.Create(request.Context(), CreateCommand{ActorID: principal.ID, IdempotencyKey: request.Header.Get("Idempotency-Key"), Type: input.Type, Value: normalized, Reason: strings.TrimSpace(input.Reason), Active: input.Active})
	if handler.mutationError(writer, request, "create IP restriction", err) {
		return
	}
	handler.reload(request)
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: receipt, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) update(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if uuid.Validate(identifier) != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La restriction est invalide.")
		return
	}
	var input mutationInput
	if !decodeJSON(writer, request, &input) {
		return
	}
	input.Type = strings.ToLower(strings.TrimSpace(input.Type))
	normalized, ok := handler.validateMutation(writer, input)
	if !ok || input.Version < 1 {
		if ok {
			writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La version est invalide.")
		}
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	receipt, err := handler.repository.Update(request.Context(), UpdateCommand{ActorID: principal.ID, RuleID: identifier, IdempotencyKey: request.Header.Get("Idempotency-Key"), Type: input.Type, Value: normalized, Reason: strings.TrimSpace(input.Reason), Active: input.Active, ExpectedVersion: input.Version})
	if handler.mutationError(writer, request, "update IP restriction", err) {
		return
	}
	handler.reload(request)
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: receipt, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) delete(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if uuid.Validate(identifier) != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La suppression est invalide.")
		return
	}
	var input struct {
		Version int64 `json:"version"`
	}
	if !decodeJSON(writer, request, &input) {
		return
	}
	if input.Version < 1 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La suppression est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	receipt, err := handler.repository.Delete(request.Context(), DeleteCommand{ActorID: principal.ID, RuleID: identifier, IdempotencyKey: request.Header.Get("Idempotency-Key"), ExpectedVersion: input.Version})
	if handler.mutationError(writer, request, "delete IP restriction", err) {
		return
	}
	handler.reload(request)
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: receipt, Meta: map[string]string{"api_version": "v3"}})
}

type mutationInput struct {
	Type    string `json:"type"`
	Value   string `json:"value"`
	Reason  string `json:"reason"`
	Active  bool   `json:"active"`
	Version int64  `json:"version,omitempty"`
}

func (handler *Handler) validateMutation(writer http.ResponseWriter, input mutationInput) (string, bool) {
	input.Type = strings.ToLower(strings.TrimSpace(input.Type))
	input.Reason = strings.TrimSpace(input.Reason)
	key := strings.TrimSpace(input.Value)
	if utf8.RuneCountInString(input.Reason) < 3 || utf8.RuneCountInString(input.Reason) > 1000 || utf8.RuneCountInString(key) > 255 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La valeur ou le motif est invalide.")
		return "", false
	}
	normalized, err := normalizeRule(input.Type, key)
	if err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Utilisez une adresse IP, un CIDR (ou ancien masque *) ou un code pays ISO à deux lettres.")
		return "", false
	}
	if input.Type == "country" && input.Active && !handler.guard.CountryEnabled() {
		writeError(writer, http.StatusConflict, "country_provider_unavailable", "Configurez un en-tête pays provenant d’un proxy de confiance avant d’activer cette règle.")
		return "", false
	}
	return normalized, true
}

func (handler *Handler) mutationError(writer http.ResponseWriter, request *http.Request, operation string, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrNotFound):
		writeError(writer, http.StatusNotFound, "not_found", "Restriction introuvable.")
	case errors.Is(err, ErrVersionConflict):
		writeError(writer, http.StatusConflict, "version_conflict", "La restriction a été modifiée. Actualisez la page.")
	case errors.Is(err, ErrDuplicate):
		writeError(writer, http.StatusConflict, "duplicate_restriction", "Cette restriction existe déjà.")
	case errors.Is(err, ErrIdempotencyConflict):
		writeError(writer, http.StatusConflict, "idempotency_conflict", "Cette clé d’idempotence est déjà utilisée.")
	default:
		handler.internalError(writer, request, operation, err)
	}
	return true
}
func (handler *Handler) reload(request *http.Request) {
	if err := handler.guard.Reload(request.Context()); err != nil {
		handler.logger.Error("reload IP restriction guard", "error", err, "request_id", request.Header.Get("X-Request-ID"))
	}
}
func (handler *Handler) internalError(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "request_id", request.Header.Get("X-Request-ID"))
	writeError(writer, http.StatusInternalServerError, "internal_error", "La gestion des restrictions IP est temporairement indisponible.")
}
func decodeJSON(writer http.ResponseWriter, request *http.Request, destination any) bool {
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if uuid.Validate(key) != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Une clé d’idempotence valide est obligatoire.")
		return false
	}
	request.Body = http.MaxBytesReader(writer, request.Body, 16<<10)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le document JSON est invalide.")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Un seul document JSON est accepté.")
		return false
	}
	return true
}
func oneOf(value string, candidates ...string) bool {
	for _, candidate := range candidates {
		if value == candidate {
			return true
		}
	}
	return false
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
