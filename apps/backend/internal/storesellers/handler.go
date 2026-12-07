package storesellers

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"lms.local/platform/internal/identity"
)

var (
	identifierPattern = regexp.MustCompile(`^(?:-?[1-9][0-9]{0,18}|[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})$`)
	rolePattern       = regexp.MustCompile(`^[a-z][a-z0-9_]{1,63}$`)
)

type Handler struct {
	repository Repository
	auth       *identity.Middleware
	logger     *slog.Logger
}

func NewHandler(repository Repository, auth *identity.Middleware, logger *slog.Logger) *Handler {
	return &Handler{repository: repository, auth: auth, logger: logger}
}

// RegisterRoutes ne déclare que des lectures : cette tranche n'écrit rien.
func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	read := func(next http.HandlerFunc) http.Handler {
		return handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission("admin_store_products_sellers", next)))
	}
	mux.Handle("GET /api/v3/admin/store-sellers", read(handler.list))
	mux.Handle("GET /api/v3/admin/store-sellers/filter-options", read(handler.filters))
}

func (handler *Handler) list(writer http.ResponseWriter, request *http.Request) {
	input := request.URL.Query()
	page, _ := strconv.Atoi(input.Get("page"))
	perPage, _ := strconv.Atoi(input.Get("per_page"))
	search := strings.TrimSpace(input.Get("search"))
	role := strings.TrimSpace(input.Get("role"))
	group := strings.TrimSpace(input.Get("group"))
	validRole := role == "" || rolePattern.MatchString(role)
	validGroup := group == "" || identifierPattern.MatchString(group)
	if utf8.RuneCountInString(search) > 160 || page < 0 || perPage < 0 || perPage > 100 || !validRole || !validGroup {
		sellerError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les filtres des vendeurs sont invalides.")
		return
	}
	result, err := handler.repository.List(request.Context(), Query{Search: search, Role: role, Group: group, Page: page, PerPage: perPage})
	if err != nil {
		handler.internal(writer, request, "list store sellers", err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result.Items, "meta": map[string]any{"api_version": "v3", "pagination": result.Page, "summary": result.Summary}})
}

func (handler *Handler) filters(writer http.ResponseWriter, request *http.Request) {
	result, err := handler.repository.Filters(request.Context())
	if err != nil {
		handler.internal(writer, request, "list store seller filters", err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}

func (handler *Handler) internal(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "request_id", request.Header.Get("X-Request-ID"))
	sellerError(writer, http.StatusInternalServerError, "internal_error", "La liste des vendeurs est temporairement indisponible.")
}

func sellerError(writer http.ResponseWriter, status int, code, message string) {
	writeJSON(writer, status, map[string]any{"success": false, "error": map[string]string{"code": code, "message": message}, "meta": map[string]string{"api_version": "v3"}})
}

func writeJSON(writer http.ResponseWriter, status int, payload any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
