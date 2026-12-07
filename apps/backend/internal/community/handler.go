package community

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"lms.local/platform/internal/identity"
)

var identifierPattern = regexp.MustCompile(`^(?:[0-9a-fA-F-]{36}|[A-Za-z0-9][A-Za-z0-9_-]{0,159})$`)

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
	list := http.Handler(http.HandlerFunc(handler.list))
	categories := http.Handler(http.HandlerFunc(handler.categories))
	show := http.Handler(http.HandlerFunc(handler.show))
	if handler.middleware != nil {
		list = handler.middleware.OptionalSession(list)
		categories = handler.middleware.OptionalSession(categories)
		show = handler.middleware.OptionalSession(show)
	}
	mux.Handle("GET /api/v3/blog", list)
	mux.Handle("GET /api/v3/blog/categories", categories)
	mux.Handle("GET /api/v3/blog/{identifier}", show)
}

func (handler *Handler) list(writer http.ResponseWriter, request *http.Request) {
	values := request.URL.Query()
	page, err := handler.repository.List(request.Context(), Query{
		Search: values.Get("search"), Category: values.Get("category"), Author: values.Get("author"), Sort: values.Get("sort"),
		Locale: requestLocale(request), ViewerID: viewerID(request), Page: positiveInteger(values.Get("page")), PerPage: positiveInteger(values.Get("per_page")),
	})
	if err != nil {
		handler.internalError(writer, request, "list blog posts", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: page.Items, Meta: map[string]any{"api_version": "v3", "pagination": page.Page}})
}

func (handler *Handler) categories(writer http.ResponseWriter, request *http.Request) {
	items, err := handler.repository.Categories(request.Context(), requestLocale(request), viewerID(request))
	if err != nil {
		handler.internalError(writer, request, "list blog categories", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: items, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) show(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if !identifierPattern.MatchString(identifier) {
		writeError(writer, http.StatusNotFound, "blog_post_not_found", "Blog post not found.")
		return
	}
	post, err := handler.repository.Find(request.Context(), identifier, requestLocale(request), viewerID(request))
	if errors.Is(err, ErrNotFound) {
		writeError(writer, http.StatusNotFound, "blog_post_not_found", "Blog post not found.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "show blog post", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: post, Meta: map[string]string{"api_version": "v3"}})
}

func viewerID(request *http.Request) string {
	if principal, ok := identity.PrincipalFromContext(request.Context()); ok {
		return principal.ID
	}
	return ""
}
func requestLocale(request *http.Request) string {
	value := strings.TrimSpace(request.URL.Query().Get("locale"))
	if value == "" {
		value = request.Header.Get("Accept-Language")
	}
	return normalizeLocale(value)
}
func positiveInteger(value string) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || parsed < 1 {
		return 0
	}
	return parsed
}
func (handler *Handler) internalError(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "path", request.URL.Path)
	writeError(writer, http.StatusInternalServerError, "internal_error", "An unexpected error occurred.")
}
func writeError(writer http.ResponseWriter, status int, code, message string) {
	writeJSON(writer, status, envelope{Success: false, Error: map[string]string{"code": code, "message": message}, Meta: map[string]string{"api_version": "v3"}})
}
func writeJSON(writer http.ResponseWriter, status int, payload envelope) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", "public, max-age=30, stale-while-revalidate=60")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
