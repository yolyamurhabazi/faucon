package discovery

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"lms.local/platform/internal/identity"
)

type Handler struct {
	repository Repository
	middleware *identity.Middleware
	logger     *slog.Logger
}

func NewHandler(repository Repository, middleware *identity.Middleware, logger *slog.Logger) *Handler {
	return &Handler{repository: repository, middleware: middleware, logger: logger}
}

func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	endpoint := http.Handler(http.HandlerFunc(handler.search))
	if handler.middleware != nil {
		endpoint = handler.middleware.OptionalSession(endpoint)
	}
	mux.Handle("GET /api/v3/search", endpoint)
}

func (handler *Handler) search(writer http.ResponseWriter, request *http.Request) {
	values := request.URL.Query()
	term := strings.TrimSpace(firstNonEmpty(values.Get("q"), values.Get("search")))
	resourceType := strings.ToLower(strings.TrimSpace(values.Get("type")))
	if len([]rune(term)) == 1 || len([]rune(term)) > 200 || (resourceType != "" && !supportedTypes[resourceType]) {
		writeJSON(writer, http.StatusUnprocessableEntity, envelope{Success: false, Error: map[string]string{
			"code": "validation_error", "message": "Use at least two characters and a supported result type.",
		}})
		return
	}
	perType, _ := strconv.Atoi(strings.TrimSpace(values.Get("per_type")))
	viewerID := ""
	if principal, ok := identity.PrincipalFromContext(request.Context()); ok {
		viewerID = principal.ID
	}
	page, err := handler.repository.Search(request.Context(), Query{
		Search: term, Type: resourceType, Locale: requestLocale(request), ViewerID: viewerID, PerType: perType,
	})
	if err != nil {
		handler.logger.Error("global discovery search", "error", err, "path", request.URL.Path)
		writeJSON(writer, http.StatusInternalServerError, envelope{Success: false, Error: map[string]string{
			"code": "internal_error", "message": "An unexpected error occurred.",
		}})
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: page, Meta: map[string]string{"api_version": "v3"}})
}

type envelope struct {
	Success bool `json:"success"`
	Data    any  `json:"data,omitempty"`
	Error   any  `json:"error,omitempty"`
	Meta    any  `json:"meta,omitempty"`
}

func writeJSON(writer http.ResponseWriter, status int, payload envelope) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func requestLocale(request *http.Request) string {
	if locale := strings.TrimSpace(request.URL.Query().Get("locale")); locale != "" {
		return normalizeLocale(locale)
	}
	accept := strings.TrimSpace(strings.Split(strings.Split(request.Header.Get("Accept-Language"), ",")[0], ";")[0])
	return normalizeLocale(accept)
}
