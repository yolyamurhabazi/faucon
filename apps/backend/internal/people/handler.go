package people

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
var clockPattern = regexp.MustCompile(`^(?:[01][0-9]|2[0-3]):[0-5][0-9]$`)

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
	handler.registerList(mux, "instructors", "teacher")
	handler.registerList(mux, "organizations", "organization")
	detail := http.Handler(http.HandlerFunc(handler.person))
	if handler.middleware != nil {
		detail = handler.middleware.OptionalSession(detail)
	}
	mux.Handle("GET /api/v3/people/{identifier}", detail)
}

func (handler *Handler) registerList(mux *http.ServeMux, path, role string) {
	endpoint := http.Handler(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		handler.list(writer, request, role)
	}))
	if handler.middleware != nil {
		endpoint = handler.middleware.OptionalSession(endpoint)
	}
	mux.Handle("GET /api/v3/"+path, endpoint)
}

func (handler *Handler) list(writer http.ResponseWriter, request *http.Request, role string) {
	values := request.URL.Query()
	viewerID := ""
	if principal, ok := identity.PrincipalFromContext(request.Context()); ok {
		viewerID = principal.ID
	}
	page, err := handler.repository.List(request.Context(), Query{
		Role: role, Search: boundedQueryValue(values.Get("search"), 200), Category: boundedQueryValue(values.Get("category"), 160),
		Country: boundedQueryValue(values.Get("country"), 64), Province: boundedQueryValue(values.Get("province"), 64),
		City: boundedQueryValue(values.Get("city"), 64), District: boundedQueryValue(values.Get("district"), 64),
		MeetingType: enumQueryValue(values.Get("meeting_type"), "all", "online", "in_person"), Population: enumQueryValue(values.Get("population"), "all", "single", "group"),
		Day:     enumQueryValue(values.Get("day"), "saturday", "sunday", "monday", "tuesday", "wednesday", "thursday", "friday"),
		MinTime: clockQueryValue(values.Get("min_time")), MaxTime: clockQueryValue(values.Get("max_time")), Verified: truthy(values.Get("verified")),
		WithCourses: truthy(values.Get("with_courses")), Sort: strings.TrimSpace(values.Get("sort")), Locale: requestLocale(request),
		ViewerID: viewerID, Page: positiveInteger(values.Get("page")), PerPage: positiveInteger(values.Get("per_page")),
	})
	if err != nil {
		handler.internalError(writer, request, "list public people", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: page.Items, Meta: map[string]any{"api_version": "v3", "pagination": page.Page}})
}

func enumQueryValue(value string, allowed ...string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	for _, candidate := range allowed {
		if value == candidate {
			return value
		}
	}
	return ""
}

func clockQueryValue(value string) string {
	value = strings.TrimSpace(value)
	if clockPattern.MatchString(value) {
		return value
	}
	return ""
}

func boundedQueryValue(value string, maximum int) string {
	value = strings.TrimSpace(value)
	if len(value) > maximum {
		return value[:maximum]
	}
	return value
}

func (handler *Handler) person(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if !identifierPattern.MatchString(identifier) {
		writeError(writer, http.StatusNotFound, "person_not_found", "Profile not found.")
		return
	}
	viewerID := ""
	if principal, ok := identity.PrincipalFromContext(request.Context()); ok {
		viewerID = principal.ID
	}
	person, err := handler.repository.Find(request.Context(), identifier, requestLocale(request), viewerID)
	if errors.Is(err, ErrNotFound) {
		writeError(writer, http.StatusNotFound, "person_not_found", "Profile not found.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "show public person", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: person, Meta: map[string]string{"api_version": "v3"}})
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

func truthy(value string) bool {
	return value == "1" || strings.EqualFold(value, "true") || strings.EqualFold(value, "on")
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
