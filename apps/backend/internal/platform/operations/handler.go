package operations

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"lms.local/platform/internal/identity"
)

type Handler struct {
	repository Repository
	auth       *identity.Middleware
	logger     *slog.Logger
}

func NewHandler(repository Repository, auth *identity.Middleware, logger *slog.Logger) *Handler {
	return &Handler{repository: repository, auth: auth, logger: logger}
}

func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/v3/admin/operations/health", handler.auth.RequireSession(identity.RequireVerified(requireAdministrator(identity.RequirePermission("admin_general_dashboard_show", http.HandlerFunc(handler.health))))))
}

func (handler *Handler) health(writer http.ResponseWriter, request *http.Request) {
	ctx, cancel := timeLimitedContext(request, 4*time.Second)
	defer cancel()
	snapshot, err := handler.repository.Snapshot(ctx)
	if err != nil {
		handler.logger.Error("operational health snapshot failed", "request_id", request.Header.Get("X-Request-ID"), "error", err)
		writeError(writer, http.StatusInternalServerError, "operations_unavailable", "Operational health is temporarily unavailable.")
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"success": true, "data": snapshot, "meta": map[string]string{"api_version": "v3"}})
}

func requireAdministrator(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		principal, ok := identity.PrincipalFromContext(request.Context())
		if !ok || !hasRole(principal, "admin") {
			writeError(writer, http.StatusForbidden, "forbidden", "Administrator access is required.")
			return
		}
		next.ServeHTTP(writer, request)
	})
}

func hasRole(principal identity.Principal, role string) bool {
	for _, current := range principal.Roles {
		if current == role {
			return true
		}
	}
	return false
}

func writeJSON(writer http.ResponseWriter, status int, value any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(value)
}

func writeError(writer http.ResponseWriter, status int, code, message string) {
	writeJSON(writer, status, map[string]any{"success": false, "error": map[string]string{"code": code, "message": message}, "meta": map[string]string{"api_version": "v3"}})
}
