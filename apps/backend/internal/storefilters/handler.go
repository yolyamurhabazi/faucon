package storefilters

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
	filterIdentifierPattern = regexp.MustCompile(`^(?:-?[1-9][0-9]{0,18}|[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})$`)
	filterLocalePattern     = regexp.MustCompile(`^[a-z]{2,3}(?:-[a-z0-9]{2,8})*$`)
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
	mux.Handle("GET /api/v3/admin/store-filters", read("admin_store_filters_list", handler.list))
	mux.Handle("GET /api/v3/admin/store-filters/category-options", read("admin_store_filters_create", handler.categoryOptions))
	mux.Handle("GET /api/v3/admin/store-filters/{identifier}", read("admin_store_filters_edit", handler.show))
	mux.Handle("POST /api/v3/admin/store-filters", write("admin_store_filters_create", handler.create))
	mux.Handle("PATCH /api/v3/admin/store-filters/{identifier}", write("admin_store_filters_edit", handler.update))
	mux.Handle("DELETE /api/v3/admin/store-filters/{identifier}", write("admin_store_filters_delete", handler.delete))
}

func (handler *Handler) list(writer http.ResponseWriter, request *http.Request) {
	page, _ := strconv.Atoi(request.URL.Query().Get("page"))
	perPage, _ := strconv.Atoi(request.URL.Query().Get("per_page"))
	search := strings.TrimSpace(request.URL.Query().Get("search"))
	category := strings.TrimSpace(request.URL.Query().Get("category"))
	locale := normalizeLocale(request.URL.Query().Get("locale"))
	if utf8.RuneCountInString(search) > 160 || page < 0 || perPage < 0 || perPage > 100 || !filterLocalePattern.MatchString(locale) || (category != "" && !filterIdentifierPattern.MatchString(category)) {
		filterError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les filtres de la boutique sont invalides.")
		return
	}
	result, err := handler.repository.List(request.Context(), Query{Search: search, CategoryID: category, Locale: locale, Page: page, PerPage: perPage})
	if err != nil {
		handler.internal(writer, request, "list store filters", err)
		return
	}
	writeFilterJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result.Items, "meta": map[string]any{"api_version": "v3", "pagination": result.Page}})
}
func (handler *Handler) categoryOptions(writer http.ResponseWriter, request *http.Request) {
	locale := normalizeLocale(request.URL.Query().Get("locale"))
	if !filterLocalePattern.MatchString(locale) {
		filterError(writer, http.StatusUnprocessableEntity, "validation_failed", "La langue est invalide.")
		return
	}
	items, err := handler.repository.CategoryOptions(request.Context(), locale)
	if err != nil {
		handler.internal(writer, request, "list store filter categories", err)
		return
	}
	writeFilterJSON(writer, http.StatusOK, map[string]any{"success": true, "data": items, "meta": map[string]any{"api_version": "v3", "count": len(items)}})
}
func (handler *Handler) show(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	locale := normalizeLocale(request.URL.Query().Get("locale"))
	if !filterIdentifierPattern.MatchString(identifier) || !filterLocalePattern.MatchString(locale) {
		filterError(writer, http.StatusNotFound, "not_found", "Filtre boutique introuvable.")
		return
	}
	item, err := handler.repository.Find(request.Context(), identifier, locale)
	if errors.Is(err, ErrNotFound) {
		filterError(writer, http.StatusNotFound, "not_found", "Filtre boutique introuvable.")
		return
	}
	if err != nil {
		handler.internal(writer, request, "show store filter", err)
		return
	}
	writeFilterJSON(writer, http.StatusOK, map[string]any{"success": true, "data": item, "meta": map[string]string{"api_version": "v3"}})
}

type filterInput struct {
	Version    int64         `json:"version"`
	CategoryID string        `json:"category_id"`
	Locale     string        `json:"locale"`
	Title      string        `json:"title"`
	Options    []OptionInput `json:"options"`
}

func (handler *Handler) create(writer http.ResponseWriter, request *http.Request) {
	input, key, ok := decodeFilterInput(writer, request, false)
	if !ok {
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Create(request.Context(), CreateCommand{ActorID: principal.ID, IdempotencyKey: key, Input: input.toDomain()})
	if handler.mutationError(writer, request, "create store filter", err) {
		return
	}
	writeFilterJSON(writer, http.StatusCreated, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}
func (handler *Handler) update(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	input, key, ok := decodeFilterInput(writer, request, true)
	if !ok {
		return
	}
	if !filterIdentifierPattern.MatchString(identifier) {
		filterError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le filtre boutique est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Update(request.Context(), UpdateCommand{ActorID: principal.ID, FilterID: identifier, IdempotencyKey: key, ExpectedVersion: input.Version, Input: input.toDomain()})
	if handler.mutationError(writer, request, "update store filter", err) {
		return
	}
	writeFilterJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}
func (handler *Handler) delete(writer http.ResponseWriter, request *http.Request) {
	identifier, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !filterIdentifierPattern.MatchString(identifier) || uuid.Validate(key) != nil {
		filterError(writer, http.StatusUnprocessableEntity, "validation_failed", "La suppression est invalide.")
		return
	}
	var input struct {
		Version int64 `json:"version"`
	}
	if !decodeFilterJSON(writer, request, 2048, &input) {
		return
	}
	if input.Version < 1 {
		filterError(writer, http.StatusUnprocessableEntity, "validation_failed", "La suppression est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Delete(request.Context(), DeleteCommand{ActorID: principal.ID, FilterID: identifier, IdempotencyKey: key, ExpectedVersion: input.Version})
	if handler.mutationError(writer, request, "delete store filter", err) {
		return
	}
	writeFilterJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}

func decodeFilterInput(writer http.ResponseWriter, request *http.Request, updating bool) (filterInput, string, bool) {
	var input filterInput
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if uuid.Validate(key) != nil || !decodeFilterJSON(writer, request, 64*1024, &input) {
		if uuid.Validate(key) != nil {
			filterError(writer, http.StatusUnprocessableEntity, "validation_failed", "La clé d’idempotence est invalide.")
		}
		return input, key, false
	}
	input.CategoryID = strings.TrimSpace(input.CategoryID)
	input.Locale = normalizeLocale(input.Locale)
	input.Title = strings.TrimSpace(input.Title)
	validOptions := len(input.Options) <= 50
	seen := map[string]bool{}
	for index := range input.Options {
		input.Options[index].PublicID = strings.TrimSpace(input.Options[index].PublicID)
		input.Options[index].Title = strings.TrimSpace(input.Options[index].Title)
		id := input.Options[index].PublicID
		if (id != "" && uuid.Validate(id) != nil) || seen[id] && id != "" || utf8.RuneCountInString(input.Options[index].Title) < 1 || utf8.RuneCountInString(input.Options[index].Title) > 255 {
			validOptions = false
		}
		if id != "" {
			seen[id] = true
		}
	}
	if (updating && input.Version < 1) || uuid.Validate(input.CategoryID) != nil || !filterLocalePattern.MatchString(input.Locale) || utf8.RuneCountInString(input.Title) < 3 || utf8.RuneCountInString(input.Title) > 255 || !validOptions {
		filterError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les informations du filtre boutique sont invalides.")
		return input, key, false
	}
	return input, key, true
}
func (input filterInput) toDomain() Input {
	return Input{CategoryID: input.CategoryID, Locale: input.Locale, Title: input.Title, Options: input.Options}
}
func decodeFilterJSON(writer http.ResponseWriter, request *http.Request, maximum int64, destination any) bool {
	request.Body = http.MaxBytesReader(writer, request.Body, maximum)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		filterError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le document JSON est invalide.")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		filterError(writer, http.StatusUnprocessableEntity, "validation_failed", "Un seul document JSON est accepté.")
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
		filterError(writer, http.StatusNotFound, "not_found", "Filtre boutique introuvable.")
	case errors.Is(err, ErrVersionConflict):
		filterError(writer, http.StatusConflict, "version_conflict", "Le filtre boutique a changé. Rechargez-le.")
	case errors.Is(err, ErrIdempotencyConflict):
		filterError(writer, http.StatusConflict, "idempotency_conflict", "Cette clé est déjà utilisée pour une autre action.")
	case errors.Is(err, ErrInvalidCategory):
		filterError(writer, http.StatusUnprocessableEntity, "invalid_category", "La catégorie boutique sélectionnée est invalide.")
	case errors.Is(err, ErrInvalidOption):
		filterError(writer, http.StatusUnprocessableEntity, "invalid_option", "Une option est invalide ou n’appartient pas à ce filtre.")
	case errors.Is(err, ErrFilterInUse):
		filterError(writer, http.StatusConflict, "filter_in_use", "Une option est encore choisie par un produit.")
	default:
		handler.internal(writer, request, operation, err)
	}
	return true
}
func (handler *Handler) internal(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "request_id", request.Header.Get("X-Request-ID"))
	filterError(writer, http.StatusInternalServerError, "internal_error", "L’administration des filtres boutique est temporairement indisponible.")
}
func filterError(writer http.ResponseWriter, status int, code, message string) {
	writeFilterJSON(writer, status, map[string]any{"success": false, "error": map[string]string{"code": code, "message": message}, "meta": map[string]string{"api_version": "v3"}})
}
func writeFilterJSON(writer http.ResponseWriter, status int, payload any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
