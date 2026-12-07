package landings

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
)

var slugPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,159}$`)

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
	mux.HandleFunc("GET /api/v3/landings/{slug}", handler.show)
}

func (handler *Handler) show(writer http.ResponseWriter, request *http.Request) {
	slug := strings.TrimSpace(request.PathValue("slug"))
	if !slugPattern.MatchString(slug) {
		writeError(writer, http.StatusNotFound, "landing_not_found", "Page introuvable.")
		return
	}
	landing, err := handler.repository.Find(request.Context(), slug, requestLocale(request))
	if errors.Is(err, ErrNotFound) {
		writeError(writer, http.StatusNotFound, "landing_not_found", "Page introuvable.")
		return
	}
	if err != nil {
		handler.logger.Error("load landing", "error", err, "slug", slug, "request_id", request.Header.Get("X-Request-ID"))
		writeError(writer, http.StatusInternalServerError, "internal_error", "La page est temporairement indisponible.")
		return
	}
	writer.Header().Set("Cache-Control", "public, max-age=60, stale-while-revalidate=300")
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: landing, Meta: map[string]string{"api_version": "v3"}})
}

func requestLocale(request *http.Request) string {
	value := strings.ToLower(strings.TrimSpace(request.URL.Query().Get("locale")))
	if value == "" {
		value = strings.ToLower(strings.TrimSpace(request.Header.Get("Accept-Language")))
	}
	if index := strings.IndexAny(value, ",;"); index >= 0 {
		value = value[:index]
	}
	if index := strings.Index(value, "-"); index >= 0 {
		value = value[:index]
	}
	if value == "" || len(value) > 16 {
		return "fr"
	}
	return value
}

func writeError(writer http.ResponseWriter, status int, code, message string) {
	writeJSON(writer, status, envelope{Success: false, Error: map[string]string{"code": code, "message": message}, Meta: map[string]string{"api_version": "v3"}})
}

func writeJSON(writer http.ResponseWriter, status int, payload envelope) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
