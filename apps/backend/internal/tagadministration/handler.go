package tagadministration

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

var tagIdentifierPattern = regexp.MustCompile(`^(?:-?[1-9][0-9]{0,18}|[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})$`)

type Handler struct {
	repository Repository
	auth       *identity.Middleware
	logger     *slog.Logger
}

func NewHandler(repository Repository, auth *identity.Middleware, logger *slog.Logger) *Handler {
	return &Handler{repository: repository, auth: auth, logger: logger}
}
func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	read := func(permission string, next http.HandlerFunc) http.Handler {
		return handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission(permission, next)))
	}
	write := func(permission string, next http.HandlerFunc) http.Handler {
		return handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission(permission, next)))
	}
	mux.Handle("GET /api/v3/admin/tags", read("admin_tags_list", handler.list))
	mux.Handle("GET /api/v3/admin/tags/{identifier}", read("admin_tags_edit", handler.show))
	mux.Handle("POST /api/v3/admin/tags", write("admin_tags_create", handler.create))
	mux.Handle("PATCH /api/v3/admin/tags/{identifier}", write("admin_tags_edit", handler.update))
	mux.Handle("DELETE /api/v3/admin/tags/{identifier}", write("admin_tags_delete", handler.delete))
}

func (handler *Handler) list(writer http.ResponseWriter, request *http.Request) {
	page, _ := strconv.Atoi(request.URL.Query().Get("page"))
	perPage, _ := strconv.Atoi(request.URL.Query().Get("per_page"))
	search := strings.TrimSpace(request.URL.Query().Get("search"))
	if utf8.RuneCountInString(search) > 160 || page < 0 || perPage < 0 || perPage > 100 {
		tagError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les filtres des tags sont invalides.")
		return
	}
	result, err := handler.repository.List(request.Context(), Query{Search: search, Page: page, PerPage: perPage})
	if err != nil {
		handler.internal(writer, request, "list tags", err)
		return
	}
	writeTagJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result.Items, "meta": map[string]any{"api_version": "v3", "pagination": result.Page}})
}
func (handler *Handler) show(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if !tagIdentifierPattern.MatchString(identifier) {
		tagError(writer, http.StatusNotFound, "not_found", "Tag introuvable.")
		return
	}
	item, err := handler.repository.Find(request.Context(), identifier)
	if errors.Is(err, ErrNotFound) {
		tagError(writer, http.StatusNotFound, "not_found", "Tag introuvable.")
		return
	}
	if err != nil {
		handler.internal(writer, request, "show tag", err)
		return
	}
	writeTagJSON(writer, http.StatusOK, map[string]any{"success": true, "data": item, "meta": map[string]string{"api_version": "v3"}})
}

type tagInput struct {
	Version int64  `json:"version"`
	Title   string `json:"title"`
}

func (handler *Handler) create(writer http.ResponseWriter, request *http.Request) {
	input, key, ok := decodeTagInput(writer, request, false)
	if !ok {
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Create(request.Context(), CreateCommand{ActorID: principal.ID, IdempotencyKey: key, Title: input.Title})
	if handler.mutationError(writer, request, "create tag", err) {
		return
	}
	writeTagJSON(writer, http.StatusCreated, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}
func (handler *Handler) update(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	input, key, ok := decodeTagInput(writer, request, true)
	if !ok {
		return
	}
	if !tagIdentifierPattern.MatchString(identifier) {
		tagError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le tag est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Update(request.Context(), UpdateCommand{ActorID: principal.ID, TagID: identifier, IdempotencyKey: key, ExpectedVersion: input.Version, Title: input.Title})
	if handler.mutationError(writer, request, "update tag", err) {
		return
	}
	writeTagJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}
func (handler *Handler) delete(writer http.ResponseWriter, request *http.Request) {
	identifier, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !tagIdentifierPattern.MatchString(identifier) || uuid.Validate(key) != nil {
		tagError(writer, http.StatusUnprocessableEntity, "validation_failed", "La suppression est invalide.")
		return
	}
	var input struct {
		Version int64 `json:"version"`
	}
	if !decodeTagJSON(writer, request, 2048, &input) {
		return
	}
	if input.Version < 1 {
		tagError(writer, http.StatusUnprocessableEntity, "validation_failed", "La suppression est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Delete(request.Context(), DeleteCommand{ActorID: principal.ID, TagID: identifier, IdempotencyKey: key, ExpectedVersion: input.Version})
	if handler.mutationError(writer, request, "delete tag", err) {
		return
	}
	writeTagJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}

func decodeTagInput(writer http.ResponseWriter, request *http.Request, updating bool) (tagInput, string, bool) {
	var input tagInput
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if uuid.Validate(key) != nil || !decodeTagJSON(writer, request, 4096, &input) {
		if uuid.Validate(key) != nil {
			tagError(writer, http.StatusUnprocessableEntity, "validation_failed", "La clé d’idempotence est invalide.")
		}
		return input, key, false
	}
	input.Title = strings.TrimSpace(input.Title)
	if (updating && input.Version < 1) || utf8.RuneCountInString(input.Title) < 3 || utf8.RuneCountInString(input.Title) > 128 {
		tagError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le titre du tag doit contenir entre 3 et 128 caractères.")
		return input, key, false
	}
	return input, key, true
}
func decodeTagJSON(writer http.ResponseWriter, request *http.Request, maximum int64, destination any) bool {
	request.Body = http.MaxBytesReader(writer, request.Body, maximum)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		tagError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le document JSON est invalide.")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		tagError(writer, http.StatusUnprocessableEntity, "validation_failed", "Un seul document JSON est accepté.")
		return false
	}
	return true
}
func (handler *Handler) mutationError(writer http.ResponseWriter, request *http.Request, operation string, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrNotFound):
		tagError(writer, http.StatusNotFound, "not_found", "Tag introuvable.")
	case errors.Is(err, ErrVersionConflict):
		tagError(writer, http.StatusConflict, "version_conflict", "Le tag a changé. Rechargez-le.")
	case errors.Is(err, ErrIdempotencyConflict):
		tagError(writer, http.StatusConflict, "idempotency_conflict", "Cette clé est déjà utilisée pour une autre action.")
	case errors.Is(err, ErrTagInUse):
		tagError(writer, http.StatusConflict, "tag_in_use", "Ce tag est encore utilisé par un contenu.")
	default:
		handler.internal(writer, request, operation, err)
	}
	return true
}
func (handler *Handler) internal(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "request_id", request.Header.Get("X-Request-ID"))
	tagError(writer, http.StatusInternalServerError, "internal_error", "L’administration des tags est temporairement indisponible.")
}
func tagError(writer http.ResponseWriter, status int, code, message string) {
	writeTagJSON(writer, status, map[string]any{"success": false, "error": map[string]string{"code": code, "message": message}, "meta": map[string]string{"api_version": "v3"}})
}
func writeTagJSON(writer http.ResponseWriter, status int, payload any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
