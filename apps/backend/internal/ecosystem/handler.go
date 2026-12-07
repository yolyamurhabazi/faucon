package ecosystem

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

var identifierPattern = regexp.MustCompile(`^(?:[0-9a-fA-F-]{36}|[A-Za-z0-9][A-Za-z0-9_-]{0,159})$`)

type Handler struct {
	repository Repository
	logger     *slog.Logger
}

type envelope struct {
	Success bool `json:"success"`
	Data    any  `json:"data,omitempty"`
	Error   any  `json:"error,omitempty"`
	Meta    any  `json:"meta,omitempty"`
}

func NewHandler(repository Repository, logger *slog.Logger) *Handler {
	return &Handler{repository: repository, logger: logger}
}

func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v3/projects", handler.projects)
	mux.HandleFunc("GET /api/v3/projects/{identifier}", handler.project)
	mux.HandleFunc("GET /api/v3/startups", handler.startups)
	mux.HandleFunc("GET /api/v3/startups/{identifier}", handler.startup)
}

func (handler *Handler) projects(writer http.ResponseWriter, request *http.Request) {
	query := request.URL.Query()
	page, err := handler.repository.ListProjects(request.Context(), ProjectQuery{
		Search: strings.TrimSpace(query.Get("search")), Skill: strings.TrimSpace(query.Get("skill")),
		Origin: strings.TrimSpace(query.Get("origin")), Collaborators: query.Get("collaborators") == "1" || strings.EqualFold(query.Get("collaborators"), "true"),
		Sort: strings.TrimSpace(query.Get("sort")), Locale: requestLocale(request), Page: positiveInteger(query.Get("page")), PerPage: positiveInteger(query.Get("per_page")),
	})
	if err != nil {
		handler.internalError(writer, request, "list projects", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: page.Items, Meta: map[string]any{"api_version": "v3", "pagination": page.Page}})
}

func (handler *Handler) project(writer http.ResponseWriter, request *http.Request) {
	handler.showProject(writer, request, strings.TrimSpace(request.PathValue("identifier")))
}

func (handler *Handler) showProject(writer http.ResponseWriter, request *http.Request, identifier string) {
	if !identifierPattern.MatchString(identifier) {
		writeError(writer, http.StatusNotFound, "project_not_found", "Project not found.")
		return
	}
	project, err := handler.repository.FindProject(request.Context(), identifier, requestLocale(request))
	if errors.Is(err, ErrNotFound) {
		writeError(writer, http.StatusNotFound, "project_not_found", "Project not found.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "show project", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: project, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) startups(writer http.ResponseWriter, request *http.Request) {
	query := request.URL.Query()
	page, err := handler.repository.ListStartups(request.Context(), StartupQuery{
		Search: strings.TrimSpace(query.Get("search")), Sector: strings.TrimSpace(query.Get("sector")), Stage: strings.TrimSpace(query.Get("stage")),
		Country: strings.TrimSpace(query.Get("country")), Sort: strings.TrimSpace(query.Get("sort")), Locale: requestLocale(request), Page: positiveInteger(query.Get("page")), PerPage: positiveInteger(query.Get("per_page")),
	})
	if err != nil {
		handler.internalError(writer, request, "list startups", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: page.Items, Meta: map[string]any{"api_version": "v3", "pagination": page.Page}})
}

func (handler *Handler) startup(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if !identifierPattern.MatchString(identifier) {
		writeError(writer, http.StatusNotFound, "startup_not_found", "Startup not found.")
		return
	}
	startup, err := handler.repository.FindStartup(request.Context(), identifier, requestLocale(request))
	if errors.Is(err, ErrNotFound) {
		writeError(writer, http.StatusNotFound, "startup_not_found", "Startup not found.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "show startup", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: startup, Meta: map[string]string{"api_version": "v3"}})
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
	handler.logger.Error(operation, "error", err, "method", request.Method, "path", request.URL.Path)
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
