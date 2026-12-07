package projectworkspace

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

const projectsPermission = "panel_professional_projects"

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

type createInput struct {
	Title                   string `json:"title"`
	Summary                 string `json:"summary"`
	Description             string `json:"description"`
	CoverImage              string `json:"cover_image"`
	DemoURL                 string `json:"demo_url"`
	RepositoryURL           string `json:"repository_url"`
	Visibility              string `json:"visibility"`
	LookingForCollaborators bool   `json:"looking_for_collaborators"`
}

func NewHandler(repository Repository, auth *identity.Middleware, logger *slog.Logger) *Handler {
	return &Handler{repository: repository, auth: auth, logger: logger}
}

func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	read := func(next http.HandlerFunc) http.Handler {
		return handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission(projectsPermission, next)))
	}
	mutate := func(next http.HandlerFunc) http.Handler {
		return handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission(projectsPermission, next)))
	}
	mux.Handle("GET /api/v3/me/projects", read(handler.list))
	mux.Handle("POST /api/v3/me/projects", mutate(handler.create))
}

func (handler *Handler) list(writer http.ResponseWriter, request *http.Request) {
	principal, _ := identity.PrincipalFromContext(request.Context())
	page, err := handler.repository.ListOwned(request.Context(), principal.ID, positiveInteger(request.URL.Query().Get("page")), positiveInteger(request.URL.Query().Get("per_page")))
	if err != nil {
		handler.internalError(writer, request, "list owned projects", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: page.Projects, Meta: map[string]any{"api_version": "v3", "pagination": page.Page}})
}

func (handler *Handler) create(writer http.ResponseWriter, request *http.Request) {
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if _, err := uuid.Parse(key); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "idempotency_key_required", "A UUID idempotency key is required.")
		return
	}
	var input createInput
	if !decodeJSON(writer, request, 32*1024, &input) {
		return
	}
	input.Title, input.Summary, input.Description = strings.TrimSpace(input.Title), strings.TrimSpace(input.Summary), strings.TrimSpace(input.Description)
	input.CoverImage, input.DemoURL, input.RepositoryURL, input.Visibility = strings.TrimSpace(input.CoverImage), strings.TrimSpace(input.DemoURL), strings.TrimSpace(input.RepositoryURL), strings.TrimSpace(input.Visibility)
	if !validInput(input) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Project fields are invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Create(request.Context(), CreateCommand{
		OwnerID: principal.ID, IdempotencyKey: key, Title: input.Title, Summary: input.Summary, Description: input.Description,
		CoverImage: input.CoverImage, DemoURL: input.DemoURL, RepositoryURL: input.RepositoryURL, Visibility: input.Visibility,
		LookingForCollaborators: input.LookingForCollaborators,
	})
	if errors.Is(err, ErrIdempotencyConflict) {
		writeError(writer, http.StatusConflict, "idempotency_conflict", "This idempotency key was already used for another project.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "create professional project", err)
		return
	}
	status := http.StatusCreated
	if result.Reused {
		status = http.StatusOK
	}
	writeJSON(writer, status, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func validInput(input createInput) bool {
	if runeLength(input.Title, 1, 160) == false || runeLength(input.Summary, 0, 600) == false || runeLength(input.Description, 0, 12000) == false || runeLength(input.CoverImage, 0, 500) == false {
		return false
	}
	if input.Visibility != "public" && input.Visibility != "connections" && input.Visibility != "members" && input.Visibility != "private" {
		return false
	}
	return safeCover(input.CoverImage) && safeHTTPURL(input.DemoURL, 255) && safeHTTPURL(input.RepositoryURL, 255)
}

func runeLength(value string, minimum, maximum int) bool {
	length := utf8.RuneCountInString(value)
	return length >= minimum && length <= maximum
}

func safeCover(value string) bool {
	if value == "" {
		return true
	}
	if strings.HasPrefix(value, "/") && !strings.Contains(value, "..") && !strings.ContainsAny(value, "\\\r\n\x00") {
		return true
	}
	return safeHTTPURL(value, 500)
}

func safeHTTPURL(value string, maximum int) bool {
	if value == "" {
		return true
	}
	if len(value) > maximum {
		return false
	}
	parsed, err := url.ParseRequestURI(value)
	return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Hostname() != "" && parsed.User == nil
}

func decodeJSON(writer http.ResponseWriter, request *http.Request, limit int64, destination any) bool {
	decoder := json.NewDecoder(io.LimitReader(request.Body, limit))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The request payload is invalid.")
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The request payload must contain one JSON object.")
		return false
	}
	return true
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
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
