package career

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

var identifierPattern = regexp.MustCompile(`^(?:[0-9a-fA-F-]{36}|[A-Za-z0-9][A-Za-z0-9_-]{0,179})$`)

type Handler struct {
	repository   Repository
	applications ApplicationRepository
	auth         *identity.Middleware
	logger       *slog.Logger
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

func (handler *Handler) EnableApplications(repository ApplicationRepository, auth *identity.Middleware) *Handler {
	handler.applications = repository
	handler.auth = auth
	return handler
}

func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v3/jobs", handler.jobs)
	mux.HandleFunc("GET /api/v3/jobs/{identifier}", handler.job)
	if handler.applications != nil && handler.auth != nil {
		mux.Handle("GET /api/v3/me/jobs/{identifier}/application", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.applicationContext))))
		mux.Handle("POST /api/v3/jobs/{identifier}/applications", handler.auth.RequireMutation(identity.RequireVerified(http.HandlerFunc(handler.submitApplication))))
		mux.Handle("GET /api/v3/me/job-applications", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.applicantApplications))))
		mux.Handle("POST /api/v3/me/job-applications/{application}/withdraw", handler.auth.RequireMutation(identity.RequireVerified(http.HandlerFunc(handler.withdrawApplication))))
		mux.Handle("GET /api/v3/recruiter/jobs/{identifier}/applications", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.recruiterApplications))))
		mux.Handle("PATCH /api/v3/recruiter/jobs/{identifier}/applications/{application}", handler.auth.RequireMutation(identity.RequireVerified(http.HandlerFunc(handler.updatePipeline))))
		mux.Handle("POST /api/v3/recruiter/jobs/{identifier}/applications/{application}/interviews", handler.auth.RequireMutation(identity.RequireVerified(http.HandlerFunc(handler.scheduleInterview))))
	}
}

func (handler *Handler) jobs(writer http.ResponseWriter, request *http.Request) {
	query := request.URL.Query()
	page, err := handler.repository.ListJobs(request.Context(), Query{
		Search: strings.TrimSpace(query.Get("search")), Skill: strings.TrimSpace(query.Get("skill")), Category: strings.TrimSpace(query.Get("category")),
		WorkArrangement: strings.TrimSpace(query.Get("work_arrangement")), PaymentType: strings.TrimSpace(query.Get("payment_type")), Country: strings.TrimSpace(query.Get("country")),
		Sort: strings.TrimSpace(query.Get("sort")), Locale: requestLocale(request), Page: positiveInteger(query.Get("page")), PerPage: positiveInteger(query.Get("per_page")),
	})
	if err != nil {
		handler.logger.Error("list jobs", "error", err, "path", request.URL.Path)
		writeError(writer, http.StatusInternalServerError, "internal_error", "An unexpected error occurred.")
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: page.Items, Meta: map[string]any{"api_version": "v3", "pagination": page.Page}})
}

func (handler *Handler) job(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if !identifierPattern.MatchString(identifier) {
		writeError(writer, http.StatusNotFound, "job_not_found", "Job not found.")
		return
	}
	job, err := handler.repository.FindJob(request.Context(), identifier, requestLocale(request))
	if errors.Is(err, ErrNotFound) {
		writeError(writer, http.StatusNotFound, "job_not_found", "Job not found.")
		return
	}
	if err != nil {
		handler.logger.Error("show job", "error", err, "path", request.URL.Path)
		writeError(writer, http.StatusInternalServerError, "internal_error", "An unexpected error occurred.")
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: job, Meta: map[string]string{"api_version": "v3"}})
}

func requestLocale(request *http.Request) string {
	value := strings.TrimSpace(request.URL.Query().Get("locale"))
	if value == "" {
		value = request.Header.Get("Accept-Language")
	}
	value = strings.ToLower(strings.TrimSpace(strings.Split(value, ",")[0]))
	if index := strings.IndexAny(value, "-_"); index > 0 {
		value = value[:index]
	}
	if len(value) < 2 || len(value) > 12 {
		return "fr"
	}
	return value
}

func positiveInteger(value string) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || parsed < 1 {
		return 0
	}
	return parsed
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
