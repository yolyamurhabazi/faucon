package jobfilters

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

// RegisterRoutes garde les six opérations derrière `admin_jobs_categories`.
// Il n'existe pas de permission `admin_jobs_filters` en base : c'est un choix
// de la source, que la cible conserve. La lecture par catégorie, qui
// n'appelait aucun contrôle, en hérite aussi.
func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	read := func(next http.HandlerFunc) http.Handler {
		return handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission("admin_jobs_categories", next)))
	}
	write := func(next http.HandlerFunc) http.Handler {
		return handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission("admin_jobs_categories", next)))
	}
	mux.Handle("GET /api/v3/admin/job-filters", read(handler.list))
	mux.Handle("GET /api/v3/admin/job-filters/categories", read(handler.categories))
	mux.Handle("GET /api/v3/admin/job-filters/by-category/{identifier}", read(handler.byCategory))
	mux.Handle("GET /api/v3/admin/job-filters/{identifier}", read(handler.show))
	mux.Handle("POST /api/v3/admin/job-filters", write(handler.create))
	mux.Handle("PATCH /api/v3/admin/job-filters/{identifier}", write(handler.update))
	mux.Handle("DELETE /api/v3/admin/job-filters/{identifier}", write(handler.delete))
}

func (handler *Handler) list(writer http.ResponseWriter, request *http.Request) {
	input := request.URL.Query()
	page, _ := strconv.Atoi(input.Get("page"))
	perPage, _ := strconv.Atoi(input.Get("per_page"))
	search := strings.TrimSpace(input.Get("search"))
	category := strings.TrimSpace(input.Get("category"))
	locale := normalizeLocale(input.Get("locale"))
	if utf8.RuneCountInString(search) > 160 || page < 0 || perPage < 0 || perPage > 100 ||
		!filterLocalePattern.MatchString(locale) ||
		(category != "" && !filterIdentifierPattern.MatchString(category)) {
		filterError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les filtres de la liste sont invalides.")
		return
	}
	result, err := handler.repository.List(request.Context(),
		Query{Search: search, CategoryID: category, Locale: locale, Page: page, PerPage: perPage})
	if err != nil {
		handler.internal(writer, request, "list job filters", err)
		return
	}
	writeFilterJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result.Items,
		"meta": map[string]any{"api_version": "v3", "pagination": result.Page, "summary": result.Summary}})
}

func (handler *Handler) categories(writer http.ResponseWriter, request *http.Request) {
	locale := normalizeLocale(request.URL.Query().Get("locale"))
	if !filterLocalePattern.MatchString(locale) {
		filterError(writer, http.StatusUnprocessableEntity, "validation_failed", "La langue est invalide.")
		return
	}
	items, err := handler.repository.Categories(request.Context(), locale)
	if err != nil {
		handler.internal(writer, request, "list job filter categories", err)
		return
	}
	writeFilterJSON(writer, http.StatusOK, map[string]any{"success": true, "data": items,
		"meta": map[string]any{"api_version": "v3", "count": len(items)}})
}

func (handler *Handler) byCategory(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	locale := normalizeLocale(request.URL.Query().Get("locale"))
	if !filterIdentifierPattern.MatchString(identifier) || !filterLocalePattern.MatchString(locale) {
		filterError(writer, http.StatusNotFound, "not_found", "Catégorie introuvable.")
		return
	}
	items, err := handler.repository.ByCategory(request.Context(), identifier, locale)
	if err != nil {
		handler.internal(writer, request, "list job filters by category", err)
		return
	}
	writeFilterJSON(writer, http.StatusOK, map[string]any{"success": true, "data": items,
		"meta": map[string]any{"api_version": "v3", "count": len(items)}})
}

func (handler *Handler) show(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	locale := normalizeLocale(request.URL.Query().Get("locale"))
	if !filterIdentifierPattern.MatchString(identifier) || !filterLocalePattern.MatchString(locale) {
		filterError(writer, http.StatusNotFound, "not_found", "Filtre introuvable.")
		return
	}
	item, err := handler.repository.Find(request.Context(), identifier, locale)
	if errors.Is(err, ErrNotFound) {
		filterError(writer, http.StatusNotFound, "not_found", "Filtre introuvable.")
		return
	}
	if err != nil {
		handler.internal(writer, request, "show job filter", err)
		return
	}
	writeFilterJSON(writer, http.StatusOK, map[string]any{"success": true, "data": item,
		"meta": map[string]string{"api_version": "v3"}})
}

type filterInput struct {
	Version    int64         `json:"version"`
	Locale     string        `json:"locale"`
	CategoryID string        `json:"category_id"`
	Title      string        `json:"title"`
	Options    []OptionInput `json:"options"`
}

func (handler *Handler) create(writer http.ResponseWriter, request *http.Request) {
	input, key, ok := decodeFilterInput(writer, request, false)
	if !ok {
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Create(request.Context(),
		CreateCommand{ActorID: principal.ID, IdempotencyKey: key, Input: input.toDomain()})
	if handler.mutationError(writer, request, "create job filter", err) {
		return
	}
	writeFilterJSON(writer, http.StatusCreated, map[string]any{"success": true, "data": result,
		"meta": map[string]string{"api_version": "v3"}})
}

func (handler *Handler) update(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	input, key, ok := decodeFilterInput(writer, request, true)
	if !ok {
		return
	}
	if !filterIdentifierPattern.MatchString(identifier) {
		filterError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le filtre est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Update(request.Context(), UpdateCommand{ActorID: principal.ID,
		FilterID: identifier, IdempotencyKey: key, ExpectedVersion: input.Version, Input: input.toDomain()})
	if handler.mutationError(writer, request, "update job filter", err) {
		return
	}
	writeFilterJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result,
		"meta": map[string]string{"api_version": "v3"}})
}

func (handler *Handler) delete(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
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
	result, err := handler.repository.Delete(request.Context(), DeleteCommand{ActorID: principal.ID,
		FilterID: identifier, IdempotencyKey: key, ExpectedVersion: input.Version})
	if handler.mutationError(writer, request, "delete job filter", err) {
		return
	}
	writeFilterJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result,
		"meta": map[string]string{"api_version": "v3"}})
}

func decodeFilterInput(writer http.ResponseWriter, request *http.Request, updating bool) (filterInput, string, bool) {
	var input filterInput
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if uuid.Validate(key) != nil {
		filterError(writer, http.StatusUnprocessableEntity, "validation_failed", "La clé d’idempotence est invalide.")
		return input, key, false
	}
	if !decodeFilterJSON(writer, request, 64*1024, &input) {
		return input, key, false
	}
	input.Locale = normalizeLocale(input.Locale)
	input.Title = strings.TrimSpace(input.Title)
	input.CategoryID = strings.TrimSpace(input.CategoryID)
	valid := len(input.Options) <= 100
	for index := range input.Options {
		option := &input.Options[index]
		option.PublicID = strings.TrimSpace(option.PublicID)
		option.Title = strings.TrimSpace(option.Title)
		if option.PublicID != "" && uuid.Validate(option.PublicID) != nil {
			valid = false
		}
		// La source sautait une option sans titre, puis l'effaçait : ici, elle
		// fait échouer l'envoi.
		if utf8.RuneCountInString(option.Title) < 3 || utf8.RuneCountInString(option.Title) > 255 {
			valid = false
		}
	}
	if (updating && input.Version < 1) || !filterLocalePattern.MatchString(input.Locale) ||
		utf8.RuneCountInString(input.Title) < 3 || utf8.RuneCountInString(input.Title) > 255 ||
		!filterIdentifierPattern.MatchString(input.CategoryID) || !valid {
		filterError(writer, http.StatusUnprocessableEntity, "validation_failed",
			"Les informations du filtre sont invalides : un titre de 3 à 255 caractères, une catégorie, et un titre de 3 à 255 caractères pour chaque option.")
		return input, key, false
	}
	return input, key, true
}

func (input filterInput) toDomain() Input {
	return Input{Locale: input.Locale, CategoryID: input.CategoryID, Title: input.Title, Options: input.Options}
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
		filterError(writer, http.StatusNotFound, "not_found", "Filtre introuvable.")
	case errors.Is(err, ErrVersionConflict):
		filterError(writer, http.StatusConflict, "version_conflict", "Le filtre a changé. Rechargez-le.")
	case errors.Is(err, ErrIdempotencyConflict):
		filterError(writer, http.StatusConflict, "idempotency_conflict", "Cette clé est déjà utilisée pour une autre action.")
	case errors.Is(err, ErrOptionInUse):
		filterError(writer, http.StatusConflict, "option_in_use", "Des offres cochent encore une option de ce filtre.")
	case errors.Is(err, ErrInvalidCategory):
		filterError(writer, http.StatusUnprocessableEntity, "invalid_category", "La catégorie est introuvable.")
	case errors.Is(err, ErrInvalidOption):
		filterError(writer, http.StatusUnprocessableEntity, "invalid_option", "Une option est invalide, répétée, ou n’appartient pas à ce filtre.")
	case errors.Is(err, ErrInvalidInput):
		filterError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les informations du filtre sont invalides.")
	default:
		handler.internal(writer, request, operation, err)
	}
	return true
}

func (handler *Handler) internal(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "request_id", request.Header.Get("X-Request-ID"))
	filterError(writer, http.StatusInternalServerError, "internal_error", "L’administration des filtres d’offres est temporairement indisponible.")
}

func filterError(writer http.ResponseWriter, status int, code, message string) {
	writeFilterJSON(writer, status, map[string]any{"success": false,
		"error": map[string]string{"code": code, "message": message},
		"meta":  map[string]string{"api_version": "v3"}})
}

func writeFilterJSON(writer http.ResponseWriter, status int, payload any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
