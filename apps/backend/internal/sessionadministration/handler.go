package sessionadministration

import (
	"encoding/csv"
	"encoding/json"
	"errors"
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
	mux.Handle("GET /api/v3/admin/login-sessions", handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission("admin_user_login_history", http.HandlerFunc(handler.list)))))
	mux.Handle("GET /api/v3/admin/login-sessions/export", handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission("admin_user_login_history_export", http.HandlerFunc(handler.export)))))
	mux.Handle("POST /api/v3/admin/login-sessions/{identifier}/revoke", handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission("admin_user_login_history_end_session", http.HandlerFunc(handler.revoke)))))
}
func (handler *Handler) list(w http.ResponseWriter, r *http.Request) {
	query, ok := parseQuery(w, r)
	if !ok {
		return
	}
	result, err := handler.repository.List(r.Context(), query)
	if err != nil {
		handler.internalError(w, r, "list login sessions", err)
		return
	}
	writeJSON(w, 200, envelope{Success: true, Data: result.Items, Meta: map[string]any{"api_version": "v3", "pagination": result.Page}})
}
func (handler *Handler) export(w http.ResponseWriter, r *http.Request) {
	query, ok := parseQuery(w, r)
	if !ok {
		return
	}
	query.Page = 1
	query.PerPage = 5000
	result, err := handler.repository.List(r.Context(), query)
	if err != nil {
		handler.internalError(w, r, "export login sessions", err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="login-sessions.csv"`)
	w.Header().Set("Cache-Control", "private, no-store")
	_, _ = w.Write([]byte{0xEF, 0xBB, 0xBF})
	writer := csv.NewWriter(w)
	_ = writer.Write([]string{"source", "status", "account", "email", "browser", "device", "operating_system", "location", "started_at", "last_seen_at", "ended_at", "expires_at"})
	for _, item := range result.Items {
		_ = writer.Write([]string{item.Source, item.Status, item.DisplayName, item.Email, item.Browser, item.Device, item.OperatingSystem, item.Location, item.StartedAt.Format(time.RFC3339), formatTime(item.LastSeenAt), formatTime(item.EndedAt), formatTime(item.ExpiresAt)})
	}
	writer.Flush()
}
func (handler *Handler) revoke(w http.ResponseWriter, r *http.Request) {
	identifier, key := strings.TrimSpace(r.PathValue("identifier")), strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if uuid.Validate(identifier) != nil || uuid.Validate(key) != nil {
		writeError(w, 422, "validation_failed", "La révocation de session est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(r.Context())
	result, err := handler.repository.Revoke(r.Context(), RevokeCommand{ActorID: principal.ID, SessionID: identifier, IdempotencyKey: key})
	if err != nil {
		switch {
		case errors.Is(err, ErrNotFound):
			writeError(w, 404, "not_found", "Session introuvable.")
		case errors.Is(err, ErrInvalidTransition):
			writeError(w, 409, "invalid_transition", "Cette session n’est plus active.")
		case errors.Is(err, ErrIdempotencyConflict):
			writeError(w, 409, "idempotency_conflict", "Cette clé d’idempotence est déjà utilisée.")
		case errors.Is(err, ErrSelfLockout):
			writeError(w, 409, "self_lockout", "Utilisez l’espace de sécurité personnel pour fermer vos propres sessions.")
		default:
			handler.internalError(w, r, "revoke login session", err)
		}
		return
	}
	writeJSON(w, 200, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}
func parseQuery(w http.ResponseWriter, r *http.Request) (Query, bool) {
	values := r.URL.Query()
	page, _ := strconv.Atoi(values.Get("page"))
	perPage, _ := strconv.Atoi(values.Get("per_page"))
	principal, _ := identity.PrincipalFromContext(r.Context())
	query := Query{ActorID: principal.ID, Search: strings.TrimSpace(values.Get("search")), Source: strings.TrimSpace(values.Get("source")), Status: strings.TrimSpace(values.Get("status")), Page: page, PerPage: perPage}
	var err error
	if query.From, err = parseDate(values.Get("from"), false); err != nil {
		writeError(w, 422, "validation_failed", "La date de début est invalide.")
		return Query{}, false
	}
	if query.To, err = parseDate(values.Get("to"), true); err != nil {
		writeError(w, 422, "validation_failed", "La date de fin est invalide.")
		return Query{}, false
	}
	if utf8.RuneCountInString(query.Search) > 160 || !oneOf(query.Source, "", "native", "legacy") || !oneOf(query.Status, "", "active", "revoked", "expired", "archived") || page < 0 || perPage < 0 || perPage > 100 || (query.From != nil && query.To != nil && !query.To.After(*query.From)) {
		writeError(w, 422, "validation_failed", "Les filtres des sessions sont invalides.")
		return Query{}, false
	}
	return query, true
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
func formatTime(value *time.Time) string {
	if value == nil {
		return ""
	}
	return value.Format(time.RFC3339)
}
func oneOf(value string, candidates ...string) bool {
	for _, candidate := range candidates {
		if value == candidate {
			return true
		}
	}
	return false
}
func (handler *Handler) internalError(w http.ResponseWriter, r *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "request_id", r.Header.Get("X-Request-ID"))
	writeError(w, 500, "internal_error", "L’administration des sessions est temporairement indisponible.")
}
func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, envelope{Success: false, Error: map[string]string{"code": code, "message": message}, Meta: map[string]string{"api_version": "v3"}})
}
func writeJSON(w http.ResponseWriter, status int, payload envelope) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
