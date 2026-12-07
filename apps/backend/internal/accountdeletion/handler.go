package accountdeletion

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
	mux.Handle("GET /api/v3/me/account-deletion-request", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.showMine))))
	mux.Handle("POST /api/v3/me/account-deletion-request", handler.auth.RequireMutation(identity.RequireVerified(http.HandlerFunc(handler.submitMine))))
	mux.Handle("DELETE /api/v3/me/account-deletion-request", handler.auth.RequireMutation(identity.RequireVerified(http.HandlerFunc(handler.cancelMine))))
	mux.Handle("GET /api/v3/admin/account-deletion-requests", handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission("admin_delete_account_requests", http.HandlerFunc(handler.list)))))
	mux.Handle("POST /api/v3/admin/account-deletion-requests/{identifier}/decision", handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission("admin_delete_account_requests_confirm", http.HandlerFunc(handler.decide)))))
}

func (handler *Handler) showMine(writer http.ResponseWriter, request *http.Request) {
	principal, _ := identity.PrincipalFromContext(request.Context())
	item, err := handler.repository.FindByAccount(request.Context(), principal.ID)
	if err != nil {
		handler.internalError(writer, request, "show account deletion request", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: item, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) submitMine(writer http.ResponseWriter, request *http.Request) {
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if uuid.Validate(key) != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La demande de suppression est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Submit(request.Context(), SubmitCommand{AccountID: principal.ID, IdempotencyKey: key})
	if handler.mutationError(writer, request, "submit account deletion request", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) cancelMine(writer http.ResponseWriter, request *http.Request) {
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if uuid.Validate(key) != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "L’annulation de la demande est invalide.")
		return
	}
	var input struct {
		Version int64 `json:"version"`
	}
	if !decodeJSON(writer, request, &input) {
		return
	}
	if input.Version < 1 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La version de la demande est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	current, err := handler.repository.FindByAccount(request.Context(), principal.ID)
	if err != nil {
		handler.internalError(writer, request, "find account deletion request for cancellation", err)
		return
	}
	if current == nil {
		writeError(writer, http.StatusNotFound, "not_found", "Demande de suppression introuvable.")
		return
	}
	result, err := handler.repository.Cancel(request.Context(), CancelCommand{AccountID: principal.ID, RequestID: current.PublicID, IdempotencyKey: key, ExpectedVersion: input.Version})
	if handler.mutationError(writer, request, "cancel account deletion request", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) list(writer http.ResponseWriter, request *http.Request) {
	values := request.URL.Query()
	page, _ := strconv.Atoi(values.Get("page"))
	perPage, _ := strconv.Atoi(values.Get("per_page"))
	query := Query{Search: strings.TrimSpace(values.Get("search")), Status: strings.TrimSpace(values.Get("status")), Page: page, PerPage: perPage}
	var err error
	if query.From, err = parseDate(values.Get("from"), false); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La date de début est invalide.")
		return
	}
	if query.To, err = parseDate(values.Get("to"), true); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La date de fin est invalide.")
		return
	}
	if utf8.RuneCountInString(query.Search) > 160 || !oneOf(query.Status, "", "pending", "approved", "rejected", "canceled") || page < 0 || perPage < 0 || perPage > 100 || (query.From != nil && query.To != nil && !query.To.After(*query.From)) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les filtres des demandes sont invalides.")
		return
	}
	result, err := handler.repository.List(request.Context(), query)
	if err != nil {
		handler.internalError(writer, request, "list account deletion requests", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result.Items, Meta: map[string]any{"api_version": "v3", "pagination": result.Page}})
}

func (handler *Handler) decide(writer http.ResponseWriter, request *http.Request) {
	identifier, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if uuid.Validate(identifier) != nil || uuid.Validate(key) != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La décision est invalide.")
		return
	}
	var input struct {
		Version  int64  `json:"version"`
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}
	if !decodeJSON(writer, request, &input) {
		return
	}
	input.Decision = strings.ToLower(strings.TrimSpace(input.Decision))
	input.Reason = strings.TrimSpace(input.Reason)
	if input.Version < 1 || !oneOf(input.Decision, "approve", "reject") || utf8.RuneCountInString(input.Reason) > 1000 || (input.Decision == "reject" && input.Reason == "") {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La version, la décision ou le motif est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Decide(request.Context(), DecideCommand{ActorID: principal.ID, RequestID: identifier, IdempotencyKey: key, Decision: input.Decision, Reason: input.Reason, ExpectedVersion: input.Version})
	if handler.mutationError(writer, request, "decide account deletion request", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) mutationError(writer http.ResponseWriter, request *http.Request, operation string, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrNotFound):
		writeError(writer, http.StatusNotFound, "not_found", "Demande de suppression introuvable.")
	case errors.Is(err, ErrVersionConflict):
		writeError(writer, http.StatusConflict, "version_conflict", "La demande a été modifiée. Actualisez la page.")
	case errors.Is(err, ErrInvalidTransition):
		writeError(writer, http.StatusConflict, "invalid_transition", "Cette action n’est plus autorisée pour cette demande.")
	case errors.Is(err, ErrIdempotencyConflict):
		writeError(writer, http.StatusConflict, "idempotency_conflict", "Cette clé d’idempotence est déjà utilisée.")
	case errors.Is(err, ErrSelfApproval):
		writeError(writer, http.StatusConflict, "self_approval", "Un administrateur ne peut pas approuver sa propre suppression.")
	case errors.Is(err, ErrLastAdministrator):
		writeError(writer, http.StatusConflict, "last_administrator", "Le dernier administrateur actif ne peut pas être supprimé.")
	default:
		handler.internalError(writer, request, operation, err)
	}
	return true
}

func decodeJSON(writer http.ResponseWriter, request *http.Request, destination any) bool {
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

func parseDate(value string, end bool) (*time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return nil, err
	}
	parsed = parsed.UTC()
	if end {
		parsed = parsed.Add(24 * time.Hour)
	}
	return &parsed, nil
}

func oneOf(value string, candidates ...string) bool {
	for _, candidate := range candidates {
		if value == candidate {
			return true
		}
	}
	return false
}

func (handler *Handler) internalError(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "request_id", request.Header.Get("X-Request-ID"))
	writeError(writer, http.StatusInternalServerError, "internal_error", "La gestion des suppressions de compte est temporairement indisponible.")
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
