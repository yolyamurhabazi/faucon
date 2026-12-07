package learning

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
)

type Handler struct {
	repository Repository
	logger     *slog.Logger
}

type apiEnvelope struct {
	Success bool `json:"success"`
	Data    any  `json:"data,omitempty"`
	Error   any  `json:"error,omitempty"`
	Meta    any  `json:"meta,omitempty"`
}

func NewHandler(repository Repository, logger *slog.Logger) *Handler {
	return &Handler{repository: repository, logger: logger}
}

func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v3/courses", handler.list)
	mux.HandleFunc("GET /api/v3/courses/categories", handler.categories)
	mux.HandleFunc("GET /api/v3/courses/{identifier}", handler.show)
}

func (handler *Handler) list(writer http.ResponseWriter, request *http.Request) {
	values := request.URL.Query()
	page, err := handler.repository.List(request.Context(), CatalogQuery{
		Search:   firstNonEmpty(values.Get("search"), values.Get("q")),
		Category: strings.TrimSpace(values.Get("category")), Type: strings.TrimSpace(values.Get("type")),
		Pricing: strings.TrimSpace(values.Get("pricing")), Sort: strings.TrimSpace(values.Get("sort")),
		Locale: requestLocale(request), Page: positiveInteger(values.Get("page")),
		PerPage: positiveInteger(values.Get("per_page")),
	})
	if err != nil {
		handler.internalError(writer, request, "list course catalogue", err)
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: page.Items, Meta: map[string]any{
		"api_version": "v3", "pagination": page.Page,
	}})
}

func (handler *Handler) show(writer http.ResponseWriter, request *http.Request) {
	course, err := handler.repository.FindPublic(request.Context(), strings.TrimSpace(request.PathValue("identifier")), requestLocale(request))
	if errors.Is(err, ErrNotFound) {
		writeAPIError(writer, http.StatusNotFound, "not_found", "Course not found.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "show course", err)
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: course, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) categories(writer http.ResponseWriter, request *http.Request) {
	items, err := handler.repository.Categories(request.Context(), requestLocale(request))
	if err != nil {
		handler.internalError(writer, request, "list course categories", err)
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiEnvelope{Success: true, Data: items, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) internalError(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "method", request.Method, "path", request.URL.Path)
	writeAPIError(writer, http.StatusInternalServerError, "internal_error", "An unexpected error occurred.")
}

func writeAPIError(writer http.ResponseWriter, status int, code, message string) {
	writeAPIJSON(writer, status, apiEnvelope{Success: false, Error: map[string]string{"code": code, "message": message}, Meta: map[string]string{"api_version": "v3"}})
}

func writeAPIJSON(writer http.ResponseWriter, status int, payload apiEnvelope) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}

func requestLocale(request *http.Request) string {
	if locale := strings.TrimSpace(request.URL.Query().Get("locale")); locale != "" {
		return normalizeLocale(locale)
	}
	accept := request.Header.Get("Accept-Language")
	if accept == "" {
		return "fr"
	}
	first := strings.TrimSpace(strings.Split(strings.Split(accept, ",")[0], ";")[0])
	return normalizeLocale(first)
}

func positiveInteger(value string) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || parsed < 1 {
		return 0
	}
	return parsed
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}
