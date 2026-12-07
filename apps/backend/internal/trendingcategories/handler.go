package trendingcategories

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

var (
	trendIdentifierPattern = regexp.MustCompile(`^(?:-?[1-9][0-9]{0,18}|[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})$`)
	trendLocalePattern     = regexp.MustCompile(`^[a-z]{2,3}(?:-[a-z0-9]{2,8})*$`)
	trendIconPattern       = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_./-]{0,254}$`)
	trendColorPattern      = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
)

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
	mux.Handle("GET /api/v3/admin/trending-categories", read("admin_trending_categories", handler.list))
	mux.Handle("GET /api/v3/admin/trending-categories/category-options", read("admin_trending_categories", handler.categoryOptions))
	mux.Handle("GET /api/v3/admin/trending-categories/{identifier}", read("admin_edit_trending_categories", handler.show))
	mux.Handle("POST /api/v3/admin/trending-categories", write("admin_create_trending_categories", handler.create))
	mux.Handle("PATCH /api/v3/admin/trending-categories/{identifier}", write("admin_edit_trending_categories", handler.update))
	mux.Handle("DELETE /api/v3/admin/trending-categories/{identifier}", write("admin_delete_trending_categories", handler.delete))
}

func (handler *Handler) list(writer http.ResponseWriter, request *http.Request) {
	page, _ := strconv.Atoi(request.URL.Query().Get("page"))
	perPage, _ := strconv.Atoi(request.URL.Query().Get("per_page"))
	search := strings.TrimSpace(request.URL.Query().Get("search"))
	locale := trendLocale(request)
	if utf8.RuneCountInString(search) > 160 || page < 0 || perPage < 0 || perPage > 100 || !trendLocalePattern.MatchString(locale) {
		trendError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les filtres des catégories tendances sont invalides.")
		return
	}
	result, err := handler.repository.List(request.Context(), Query{Search: search, Locale: locale, Page: page, PerPage: perPage})
	if err != nil {
		handler.internal(writer, request, "list trending categories", err)
		return
	}
	writeTrendJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result.Items, "meta": map[string]any{"api_version": "v3", "pagination": result.Page}})
}
func (handler *Handler) categoryOptions(writer http.ResponseWriter, request *http.Request) {
	locale := trendLocale(request)
	if !trendLocalePattern.MatchString(locale) {
		trendError(writer, http.StatusUnprocessableEntity, "validation_failed", "La langue est invalide.")
		return
	}
	items, err := handler.repository.CategoryOptions(request.Context(), locale)
	if err != nil {
		handler.internal(writer, request, "list trending category options", err)
		return
	}
	writeTrendJSON(writer, http.StatusOK, map[string]any{"success": true, "data": items, "meta": map[string]string{"api_version": "v3"}})
}
func (handler *Handler) show(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if !trendIdentifierPattern.MatchString(identifier) {
		trendError(writer, http.StatusNotFound, "not_found", "Catégorie tendance introuvable.")
		return
	}
	item, err := handler.repository.Find(request.Context(), identifier, trendLocale(request))
	if errors.Is(err, ErrNotFound) {
		trendError(writer, http.StatusNotFound, "not_found", "Catégorie tendance introuvable.")
		return
	}
	if err != nil {
		handler.internal(writer, request, "show trending category", err)
		return
	}
	writeTrendJSON(writer, http.StatusOK, map[string]any{"success": true, "data": item, "meta": map[string]string{"api_version": "v3"}})
}

type trendInput struct {
	Version    int64  `json:"version"`
	CategoryID string `json:"category_id"`
	Icon       string `json:"icon"`
	Color      string `json:"color"`
}

func (handler *Handler) create(writer http.ResponseWriter, request *http.Request) {
	input, key, ok := decodeTrendInput(writer, request, false)
	if !ok {
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Create(request.Context(), CreateCommand{ActorID: principal.ID, IdempotencyKey: key, Locale: trendLocale(request), Input: Input{CategoryID: input.CategoryID, Icon: input.Icon, Color: input.Color}})
	if handler.mutationError(writer, request, "create trending category", err) {
		return
	}
	writeTrendJSON(writer, http.StatusCreated, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}
func (handler *Handler) update(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	input, key, ok := decodeTrendInput(writer, request, true)
	if !ok {
		return
	}
	if !trendIdentifierPattern.MatchString(identifier) {
		trendError(writer, http.StatusUnprocessableEntity, "validation_failed", "La catégorie tendance est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Update(request.Context(), UpdateCommand{ActorID: principal.ID, TrendID: identifier, IdempotencyKey: key, Locale: trendLocale(request), ExpectedVersion: input.Version, Input: Input{CategoryID: input.CategoryID, Icon: input.Icon, Color: input.Color}})
	if handler.mutationError(writer, request, "update trending category", err) {
		return
	}
	writeTrendJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}
func (handler *Handler) delete(writer http.ResponseWriter, request *http.Request) {
	identifier, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !trendIdentifierPattern.MatchString(identifier) || uuid.Validate(key) != nil {
		trendError(writer, http.StatusUnprocessableEntity, "validation_failed", "La suppression est invalide.")
		return
	}
	var input struct {
		Version int64 `json:"version"`
	}
	if !decodeTrendJSON(writer, request, 2048, &input) {
		return
	}
	if input.Version < 1 {
		trendError(writer, http.StatusUnprocessableEntity, "validation_failed", "La suppression est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Delete(request.Context(), DeleteCommand{ActorID: principal.ID, TrendID: identifier, IdempotencyKey: key, ExpectedVersion: input.Version})
	if handler.mutationError(writer, request, "delete trending category", err) {
		return
	}
	writeTrendJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}

func decodeTrendInput(writer http.ResponseWriter, request *http.Request, updating bool) (trendInput, string, bool) {
	var input trendInput
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if uuid.Validate(key) != nil || !decodeTrendJSON(writer, request, 4096, &input) {
		if uuid.Validate(key) != nil {
			trendError(writer, http.StatusUnprocessableEntity, "validation_failed", "La clé d’idempotence est invalide.")
		}
		return input, key, false
	}
	input.CategoryID = strings.TrimSpace(input.CategoryID)
	input.Icon = strings.TrimSpace(input.Icon)
	input.Color = strings.ToUpper(strings.TrimSpace(input.Color))
	if (updating && input.Version < 1) || !trendIdentifierPattern.MatchString(input.CategoryID) || !trendIconPattern.MatchString(input.Icon) || !trendColorPattern.MatchString(input.Color) {
		trendError(writer, http.StatusUnprocessableEntity, "validation_failed", "La catégorie, l’icône ou la couleur est invalide.")
		return input, key, false
	}
	return input, key, true
}
func decodeTrendJSON(writer http.ResponseWriter, request *http.Request, maximum int64, destination any) bool {
	request.Body = http.MaxBytesReader(writer, request.Body, maximum)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		trendError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le document JSON est invalide.")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		trendError(writer, http.StatusUnprocessableEntity, "validation_failed", "Un seul document JSON est accepté.")
		return false
	}
	return true
}
func trendLocale(request *http.Request) string {
	value := strings.ToLower(strings.TrimSpace(request.URL.Query().Get("locale")))
	if value == "" {
		value = "fr"
	}
	return value
}
func (handler *Handler) mutationError(writer http.ResponseWriter, request *http.Request, operation string, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrNotFound):
		trendError(writer, http.StatusNotFound, "not_found", "Catégorie tendance introuvable.")
	case errors.Is(err, ErrVersionConflict):
		trendError(writer, http.StatusConflict, "version_conflict", "La catégorie tendance a changé. Rechargez-la.")
	case errors.Is(err, ErrIdempotencyConflict):
		trendError(writer, http.StatusConflict, "idempotency_conflict", "Cette clé est déjà utilisée pour une autre action.")
	case errors.Is(err, ErrInvalidCategory):
		trendError(writer, http.StatusUnprocessableEntity, "invalid_category", "La catégorie pédagogique sélectionnée est introuvable.")
	default:
		handler.internal(writer, request, operation, err)
	}
	return true
}
func (handler *Handler) internal(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "request_id", request.Header.Get("X-Request-ID"))
	trendError(writer, http.StatusInternalServerError, "internal_error", "L’administration des catégories tendances est temporairement indisponible.")
}
func trendError(writer http.ResponseWriter, status int, code, message string) {
	writeTrendJSON(writer, status, map[string]any{"success": false, "error": map[string]string{"code": code, "message": message}, "meta": map[string]string{"api_version": "v3"}})
}
func writeTrendJSON(writer http.ResponseWriter, status int, payload any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
