package categoryadministration

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

var (
	categoryIdentifierPattern = regexp.MustCompile(`^(?:-?[1-9][0-9]{0,18}|[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})$`)
	categoryLocalePattern     = regexp.MustCompile(`^[a-z]{2,3}(?:-[a-z0-9]{2,8})*$`)
	categorySlugPattern       = regexp.MustCompile(`^[\pL\pN]+(?:-[\pL\pN]+)*$`)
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
	mux.Handle("GET /api/v3/admin/categories", read("admin_categories_list", handler.list))
	mux.Handle("GET /api/v3/admin/categories/parent-options", read("admin_categories_create", handler.parentOptions))
	mux.Handle("GET /api/v3/admin/categories/{identifier}", read("admin_categories_edit", handler.show))
	mux.Handle("POST /api/v3/admin/categories", write("admin_categories_create", handler.create))
	mux.Handle("PATCH /api/v3/admin/categories/{identifier}", write("admin_categories_edit", handler.update))
	mux.Handle("DELETE /api/v3/admin/categories/{identifier}", write("admin_categories_delete", handler.delete))
}

func (handler *Handler) list(writer http.ResponseWriter, request *http.Request) {
	page, _ := strconv.Atoi(request.URL.Query().Get("page"))
	perPage, _ := strconv.Atoi(request.URL.Query().Get("per_page"))
	search := strings.TrimSpace(request.URL.Query().Get("search"))
	locale := normalizeLocale(request.URL.Query().Get("locale"))
	enabled, enabledOK := parseEnabledFilter(request.URL.Query().Get("enabled"))
	if utf8.RuneCountInString(search) > 160 || page < 0 || perPage < 0 || perPage > 100 || !categoryLocalePattern.MatchString(locale) || !enabledOK {
		categoryError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les filtres des catégories sont invalides.")
		return
	}
	result, err := handler.repository.List(request.Context(), Query{Search: search, Locale: locale, Enabled: enabled, Page: page, PerPage: perPage})
	if err != nil {
		handler.internal(writer, request, "list learning categories", err)
		return
	}
	writeCategoryJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result.Items, "meta": map[string]any{"api_version": "v3", "pagination": result.Page}})
}

func (handler *Handler) parentOptions(writer http.ResponseWriter, request *http.Request) {
	locale := normalizeLocale(request.URL.Query().Get("locale"))
	if !categoryLocalePattern.MatchString(locale) {
		categoryError(writer, http.StatusUnprocessableEntity, "validation_failed", "La langue est invalide.")
		return
	}
	items, err := handler.repository.ParentOptions(request.Context(), locale)
	if err != nil {
		handler.internal(writer, request, "list learning category parent options", err)
		return
	}
	writeCategoryJSON(writer, http.StatusOK, map[string]any{"success": true, "data": items, "meta": map[string]any{"api_version": "v3", "count": len(items)}})
}

func (handler *Handler) show(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	locale := normalizeLocale(request.URL.Query().Get("locale"))
	if !categoryIdentifierPattern.MatchString(identifier) || !categoryLocalePattern.MatchString(locale) {
		categoryError(writer, http.StatusNotFound, "not_found", "Catégorie introuvable.")
		return
	}
	item, err := handler.repository.Find(request.Context(), identifier, locale)
	if errors.Is(err, ErrNotFound) {
		categoryError(writer, http.StatusNotFound, "not_found", "Catégorie introuvable.")
		return
	}
	if err != nil {
		handler.internal(writer, request, "show learning category", err)
		return
	}
	writeCategoryJSON(writer, http.StatusOK, map[string]any{"success": true, "data": item, "meta": map[string]string{"api_version": "v3"}})
}

type categoryInput struct {
	Version       int64  `json:"version"`
	ParentID      string `json:"parent_id"`
	Slug          string `json:"slug"`
	Enabled       bool   `json:"enabled"`
	DisplayOrder  int    `json:"display_order"`
	Icon          string `json:"icon"`
	SecondaryIcon string `json:"secondary_icon"`
	CoverImage    string `json:"cover_image"`
	OverlayImage  string `json:"overlay_image"`
	Locale        string `json:"locale"`
	Title         string `json:"title"`
	Subtitle      string `json:"subtitle"`
	SEOTitle      string `json:"seo_title"`
	SEOContent    string `json:"seo_content"`
}

func (handler *Handler) create(writer http.ResponseWriter, request *http.Request) {
	input, key, ok := decodeCategoryInput(writer, request, false)
	if !ok {
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Create(request.Context(), CreateCommand{ActorID: principal.ID, IdempotencyKey: key, Input: input.toDomain()})
	if handler.mutationError(writer, request, "create learning category", err) {
		return
	}
	writeCategoryJSON(writer, http.StatusCreated, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}

func (handler *Handler) update(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	input, key, ok := decodeCategoryInput(writer, request, true)
	if !ok {
		return
	}
	if !categoryIdentifierPattern.MatchString(identifier) {
		categoryError(writer, http.StatusUnprocessableEntity, "validation_failed", "La catégorie est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Update(request.Context(), UpdateCommand{ActorID: principal.ID, CategoryID: identifier, IdempotencyKey: key, ExpectedVersion: input.Version, Input: input.toDomain()})
	if handler.mutationError(writer, request, "update learning category", err) {
		return
	}
	writeCategoryJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}

func (handler *Handler) delete(writer http.ResponseWriter, request *http.Request) {
	identifier, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !categoryIdentifierPattern.MatchString(identifier) || uuid.Validate(key) != nil {
		categoryError(writer, http.StatusUnprocessableEntity, "validation_failed", "La suppression est invalide.")
		return
	}
	var input struct {
		Version int64 `json:"version"`
	}
	if !decodeCategoryJSON(writer, request, 2048, &input) {
		return
	}
	if input.Version < 1 {
		categoryError(writer, http.StatusUnprocessableEntity, "validation_failed", "La suppression est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Delete(request.Context(), DeleteCommand{ActorID: principal.ID, CategoryID: identifier, IdempotencyKey: key, ExpectedVersion: input.Version})
	if handler.mutationError(writer, request, "delete learning category", err) {
		return
	}
	writeCategoryJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}

func decodeCategoryInput(writer http.ResponseWriter, request *http.Request, updating bool) (categoryInput, string, bool) {
	var input categoryInput
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if uuid.Validate(key) != nil || !decodeCategoryJSON(writer, request, 64*1024, &input) {
		if uuid.Validate(key) != nil {
			categoryError(writer, http.StatusUnprocessableEntity, "validation_failed", "La clé d’idempotence est invalide.")
		}
		return input, key, false
	}
	input.ParentID, input.Slug = strings.TrimSpace(input.ParentID), strings.ToLower(strings.Trim(strings.TrimSpace(input.Slug), "-"))
	input.Locale, input.Title = normalizeLocale(input.Locale), strings.TrimSpace(input.Title)
	input.Subtitle, input.SEOTitle, input.SEOContent = strings.TrimSpace(input.Subtitle), strings.TrimSpace(input.SEOTitle), strings.TrimSpace(input.SEOContent)
	input.Icon, input.SecondaryIcon = strings.TrimSpace(input.Icon), strings.TrimSpace(input.SecondaryIcon)
	input.CoverImage, input.OverlayImage = strings.TrimSpace(input.CoverImage), strings.TrimSpace(input.OverlayImage)
	validParent := input.ParentID == "" || uuid.Validate(input.ParentID) == nil
	validSlug := input.Slug == "" || (utf8.RuneCountInString(input.Slug) <= 255 && categorySlugPattern.MatchString(input.Slug))
	validMedia := safeMediaReference(input.Icon) && safeMediaReference(input.SecondaryIcon) && safeMediaReference(input.CoverImage) && safeMediaReference(input.OverlayImage)
	if (updating && input.Version < 1) || !validParent || !validSlug || !categoryLocalePattern.MatchString(input.Locale) || utf8.RuneCountInString(input.Title) < 3 || utf8.RuneCountInString(input.Title) > 255 || input.DisplayOrder < 0 || input.DisplayOrder > 1_000_000 || utf8.RuneCountInString(input.Subtitle) > 1000 || utf8.RuneCountInString(input.SEOTitle) > 255 || utf8.RuneCountInString(input.SEOContent) > 50_000 || !validMedia {
		categoryError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les informations de la catégorie sont invalides.")
		return input, key, false
	}
	return input, key, true
}

func (input categoryInput) toDomain() Input {
	return Input{ParentID: input.ParentID, Slug: input.Slug, Enabled: input.Enabled, DisplayOrder: input.DisplayOrder, Icon: input.Icon, SecondaryIcon: input.SecondaryIcon, CoverImage: input.CoverImage, OverlayImage: input.OverlayImage, Locale: input.Locale, Title: input.Title, Subtitle: input.Subtitle, SEOTitle: input.SEOTitle, SEOContent: input.SEOContent}
}

func parseEnabledFilter(raw string) (*bool, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return nil, true
	case "true", "1":
		value := true
		return &value, true
	case "false", "0":
		value := false
		return &value, true
	default:
		return nil, false
	}
}

func safeMediaReference(value string) bool {
	if utf8.RuneCountInString(value) > 500 || strings.HasPrefix(value, "//") {
		return false
	}
	for _, character := range value {
		if unicode.IsControl(character) {
			return false
		}
	}
	if value == "" {
		return true
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return false
	}
	return parsed.Scheme == "" || parsed.Scheme == "http" || parsed.Scheme == "https"
}

func decodeCategoryJSON(writer http.ResponseWriter, request *http.Request, maximum int64, destination any) bool {
	request.Body = http.MaxBytesReader(writer, request.Body, maximum)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		categoryError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le document JSON est invalide.")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		categoryError(writer, http.StatusUnprocessableEntity, "validation_failed", "Un seul document JSON est accepté.")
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
		categoryError(writer, http.StatusNotFound, "not_found", "Catégorie introuvable.")
	case errors.Is(err, ErrVersionConflict):
		categoryError(writer, http.StatusConflict, "version_conflict", "La catégorie a changé. Rechargez-la.")
	case errors.Is(err, ErrIdempotencyConflict):
		categoryError(writer, http.StatusConflict, "idempotency_conflict", "Cette clé est déjà utilisée pour une autre action.")
	case errors.Is(err, ErrDuplicateSlug):
		categoryError(writer, http.StatusConflict, "duplicate_slug", "Ce slug est déjà utilisé.")
	case errors.Is(err, ErrInvalidParent):
		categoryError(writer, http.StatusUnprocessableEntity, "invalid_parent", "La catégorie parente est invalide.")
	case errors.Is(err, ErrCategoryInUse):
		categoryError(writer, http.StatusConflict, "category_in_use", "Cette catégorie possède encore des sous-catégories ou des contenus associés.")
	default:
		handler.internal(writer, request, operation, err)
	}
	return true
}

func (handler *Handler) internal(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "request_id", request.Header.Get("X-Request-ID"))
	categoryError(writer, http.StatusInternalServerError, "internal_error", "L’administration des catégories est temporairement indisponible.")
}

func categoryError(writer http.ResponseWriter, status int, code, message string) {
	writeCategoryJSON(writer, status, map[string]any{"success": false, "error": map[string]string{"code": code, "message": message}, "meta": map[string]string{"api_version": "v3"}})
}

func writeCategoryJSON(writer http.ResponseWriter, status int, payload any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
