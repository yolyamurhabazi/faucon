package notifications

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

type Handler struct {
	repository Repository
	middleware *identity.Middleware
	logger     *slog.Logger
}
type envelope struct {
	Success bool `json:"success"`
	Data    any  `json:"data,omitempty"`
	Error   any  `json:"error,omitempty"`
	Meta    any  `json:"meta,omitempty"`
}

func NewHandler(repository Repository, middleware *identity.Middleware, logger *slog.Logger) *Handler {
	return &Handler{repository: repository, middleware: middleware, logger: logger}
}
func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	read := func(next http.HandlerFunc) http.Handler { return next }
	mutation := read
	if handler.middleware != nil {
		read = func(next http.HandlerFunc) http.Handler {
			return handler.middleware.RequireSession(identity.RequireVerified(identity.RequirePermission("panel_notifications_lists", next)))
		}
		mutation = func(next http.HandlerFunc) http.Handler {
			return handler.middleware.RequireMutation(identity.RequireVerified(identity.RequirePermission("panel_notifications_lists", next)))
		}
	}
	mux.Handle("GET /api/v3/me/notifications", read(handler.list))
	mux.Handle("GET /api/v3/me/notifications/unread-count", read(handler.unread))
	mux.Handle("POST /api/v3/me/notifications/read-all", mutation(handler.readAll))
	mux.Handle("POST /api/v3/me/notifications/{notificationID}/read", mutation(handler.read))
	mux.Handle("POST /api/v3/me/notifications/{notificationID}/dismiss", mutation(handler.dismiss))
}

func (handler *Handler) list(writer http.ResponseWriter, request *http.Request) {
	principal, _ := identity.PrincipalFromContext(request.Context())
	query := request.URL.Query()
	status := strings.ToLower(strings.TrimSpace(query.Get("status")))
	if status == "" {
		status = "all"
	}
	if status != "all" && status != "unread" && status != "read" {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Filtre invalide.")
		return
	}
	page, err := handler.repository.List(request.Context(), Query{AccountID: principal.ID, Locale: request.Header.Get("Accept-Language"), Status: status, Page: positive(query.Get("page")), PerPage: positive(query.Get("per_page"))})
	if err != nil {
		handler.internal(writer, request, "list notifications", err)
		return
	}
	private(writer)
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: page.Items, Meta: map[string]any{"api_version": "v3", "pagination": page.Pagination, "unread": page.Unread}})
}
func (handler *Handler) unread(writer http.ResponseWriter, request *http.Request) {
	principal, _ := identity.PrincipalFromContext(request.Context())
	count, err := handler.repository.UnreadCount(request.Context(), principal.ID)
	if err != nil {
		handler.internal(writer, request, "count notifications", err)
		return
	}
	private(writer)
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: map[string]int{"unread": count}})
}
func (handler *Handler) read(writer http.ResponseWriter, request *http.Request) {
	principal, _ := identity.PrincipalFromContext(request.Context())
	id := request.PathValue("notificationID")
	if !validNotificationIdentifier(id) {
		writeError(writer, http.StatusNotFound, "not_found", "Notification introuvable.")
		return
	}
	item, err := handler.repository.MarkRead(request.Context(), principal.ID, id)
	if handler.mutationError(writer, request, "read notification", err) {
		return
	}
	private(writer)
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: item})
}
func (handler *Handler) readAll(writer http.ResponseWriter, request *http.Request) {
	principal, _ := identity.PrincipalFromContext(request.Context())
	count, err := handler.repository.MarkAllRead(request.Context(), principal.ID)
	if err != nil {
		handler.internal(writer, request, "read all notifications", err)
		return
	}
	private(writer)
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: map[string]int64{"updated": count}})
}
func (handler *Handler) dismiss(writer http.ResponseWriter, request *http.Request) {
	principal, _ := identity.PrincipalFromContext(request.Context())
	id := request.PathValue("notificationID")
	if !validNotificationIdentifier(id) {
		writeError(writer, http.StatusNotFound, "not_found", "Notification introuvable.")
		return
	}
	err := handler.repository.Dismiss(request.Context(), principal.ID, id)
	if handler.mutationError(writer, request, "dismiss notification", err) {
		return
	}
	private(writer)
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: map[string]bool{"dismissed": true}})
}
func (handler *Handler) mutationError(writer http.ResponseWriter, request *http.Request, operation string, err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrNotFound) {
		writeError(writer, http.StatusNotFound, "not_found", "Notification introuvable.")
		return true
	}
	handler.internal(writer, request, operation, err)
	return true
}
func (handler *Handler) internal(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "path", request.URL.Path)
	writeError(writer, http.StatusInternalServerError, "internal_error", "Le service de notifications est indisponible.")
}
func private(writer http.ResponseWriter) {
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.Header().Set("Vary", "Cookie")
}
func writeJSON(writer http.ResponseWriter, status int, payload envelope) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
func writeError(writer http.ResponseWriter, status int, code, message string) {
	writeJSON(writer, status, envelope{Success: false, Error: map[string]string{"code": code, "message": message}})
}
func positive(value string) int {
	number, err := strconv.Atoi(value)
	if err != nil || number < 1 {
		return 0
	}
	return number
}

func validNotificationIdentifier(value string) bool {
	if uuid.Validate(value) == nil {
		return true
	}
	const prefix = "legacy:"
	if !strings.HasPrefix(value, prefix) {
		return false
	}
	raw := strings.TrimPrefix(value, prefix)
	if raw == "" || len(raw) > 19 {
		return false
	}
	identifier, err := strconv.ParseInt(raw, 10, 64)
	return err == nil && identifier > 0
}
