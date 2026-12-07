package jobcategories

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
	categoryIdentifierPattern = regexp.MustCompile(`^(?:-?[1-9][0-9]{0,18}|[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})$`)
	categoryLocalePattern     = regexp.MustCompile(`^[a-z]{2,3}(?:-[a-z0-9]{2,8})*$`)
)

type Handler struct {
	repository Repository
	auth       *identity.Middleware
	logger     *slog.Logger
}

func NewHandler(repository Repository, auth *identity.Middleware, logger *slog.Logger) *Handler {
	return &Handler{repository: repository, auth: auth, logger: logger}
}

// RegisterRoutes garde les cinq opérations derrière la permission unique du
// domaine, `admin_jobs_categories`. La recherche de la source n'avait aucun
// contrôle : la liste de choix qui la remplace en a un.
func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	read := func(next http.HandlerFunc) http.Handler {
		return handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission("admin_jobs_categories", next)))
	}
	write := func(next http.HandlerFunc) http.Handler {
		return handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission("admin_jobs_categories", next)))
	}
	mux.Handle("GET /api/v3/admin/job-categories", read(handler.list))
	mux.Handle("GET /api/v3/admin/job-categories/options", read(handler.options))
	mux.Handle("GET /api/v3/admin/job-categories/{identifier}", read(handler.show))
	mux.Handle("POST /api/v3/admin/job-categories", write(handler.create))
	mux.Handle("PATCH /api/v3/admin/job-categories/{identifier}", write(handler.update))
	mux.Handle("DELETE /api/v3/admin/job-categories/{identifier}", write(handler.delete))
}

func (handler *Handler) list(writer http.ResponseWriter, request *http.Request) {
	input := request.URL.Query()
	page, _ := strconv.Atoi(input.Get("page"))
	perPage, _ := strconv.Atoi(input.Get("per_page"))
	search := strings.TrimSpace(input.Get("search"))
	locale := normalizeLocale(input.Get("locale"))
	if utf8.RuneCountInString(search) > 160 || page < 0 || perPage < 0 || perPage > 100 ||
		!categoryLocalePattern.MatchString(locale) {
		categoryError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les filtres des catégories sont invalides.")
		return
	}
	result, err := handler.repository.List(request.Context(), Query{Search: search, Locale: locale, Page: page, PerPage: perPage})
	if err != nil {
		handler.internal(writer, request, "list job categories", err)
		return
	}
	writeCategoryJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result.Items,
		"meta": map[string]any{"api_version": "v3", "pagination": result.Page, "summary": result.Summary}})
}

func (handler *Handler) options(writer http.ResponseWriter, request *http.Request) {
	locale := normalizeLocale(request.URL.Query().Get("locale"))
	if !categoryLocalePattern.MatchString(locale) {
		categoryError(writer, http.StatusUnprocessableEntity, "validation_failed", "La langue est invalide.")
		return
	}
	items, err := handler.repository.Options(request.Context(), locale)
	if err != nil {
		handler.internal(writer, request, "list job category options", err)
		return
	}
	writeCategoryJSON(writer, http.StatusOK, map[string]any{"success": true, "data": items,
		"meta": map[string]any{"api_version": "v3", "count": len(items)}})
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
		handler.internal(writer, request, "show job category", err)
		return
	}
	writeCategoryJSON(writer, http.StatusOK, map[string]any{"success": true, "data": item, "meta": map[string]string{"api_version": "v3"}})
}

type categoryInput struct {
	Version              int64              `json:"version"`
	Locale               string             `json:"locale"`
	IconPath             string             `json:"icon_path"`
	Active               bool               `json:"active"`
	Title                string             `json:"title"`
	Subtitle             string             `json:"subtitle"`
	BottomSEOTitle       string             `json:"bottom_seo_title"`
	BottomSEODescription string             `json:"bottom_seo_description"`
	SubCategories        []SubCategoryInput `json:"sub_categories"`
}

func (handler *Handler) create(writer http.ResponseWriter, request *http.Request) {
	input, key, ok := decodeCategoryInput(writer, request, false)
	if !ok {
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Create(request.Context(), CreateCommand{ActorID: principal.ID, IdempotencyKey: key, Input: input.toDomain()})
	if handler.mutationError(writer, request, "create job category", err) {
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
	result, err := handler.repository.Update(request.Context(), UpdateCommand{ActorID: principal.ID, CategoryID: identifier,
		IdempotencyKey: key, ExpectedVersion: input.Version, Input: input.toDomain()})
	if handler.mutationError(writer, request, "update job category", err) {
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
	result, err := handler.repository.Delete(request.Context(), DeleteCommand{ActorID: principal.ID, CategoryID: identifier,
		IdempotencyKey: key, ExpectedVersion: input.Version})
	if handler.mutationError(writer, request, "delete job category", err) {
		return
	}
	writeCategoryJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}

func decodeCategoryInput(writer http.ResponseWriter, request *http.Request, updating bool) (categoryInput, string, bool) {
	var input categoryInput
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if uuid.Validate(key) != nil {
		categoryError(writer, http.StatusUnprocessableEntity, "validation_failed", "La clé d’idempotence est invalide.")
		return input, key, false
	}
	if !decodeCategoryJSON(writer, request, 128*1024, &input) {
		return input, key, false
	}
	input.Locale = normalizeLocale(input.Locale)
	input.Title = strings.TrimSpace(input.Title)
	input.IconPath = strings.TrimSpace(input.IconPath)
	valid := len(input.SubCategories) <= 100
	seen := map[string]bool{}
	for index := range input.SubCategories {
		child := &input.SubCategories[index]
		child.PublicID = strings.TrimSpace(child.PublicID)
		child.Title = strings.TrimSpace(child.Title)
		child.IconPath = strings.TrimSpace(child.IconPath)
		if child.PublicID != "" {
			if uuid.Validate(child.PublicID) != nil || seen[child.PublicID] {
				valid = false
			}
			seen[child.PublicID] = true
		}
		if utf8.RuneCountInString(child.Title) < 3 || utf8.RuneCountInString(child.Title) > 255 ||
			utf8.RuneCountInString(strings.TrimSpace(child.Subtitle)) < 3 || child.IconPath == "" ||
			utf8.RuneCountInString(child.BottomSEOTitle) > 255 {
			valid = false
		}
	}
	if (updating && input.Version < 1) || !categoryLocalePattern.MatchString(input.Locale) ||
		utf8.RuneCountInString(input.Title) < 3 || utf8.RuneCountInString(input.Title) > 255 ||
		utf8.RuneCountInString(strings.TrimSpace(input.Subtitle)) < 3 || input.IconPath == "" ||
		utf8.RuneCountInString(input.BottomSEOTitle) > 255 || !valid {
		categoryError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les informations de la catégorie sont invalides : titre et sous-titre d’au moins trois caractères, et une icône, pour la catégorie comme pour chaque sous-catégorie.")
		return input, key, false
	}
	return input, key, true
}

func (input categoryInput) toDomain() Input {
	return Input{
		Locale: input.Locale, IconPath: input.IconPath, Active: input.Active,
		Title: input.Title, Subtitle: input.Subtitle,
		BottomSEOTitle: input.BottomSEOTitle, BottomSEODescription: input.BottomSEODescription,
		SubCategories: input.SubCategories,
	}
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
	case errors.Is(err, ErrCategoryInUse):
		categoryError(writer, http.StatusConflict, "category_in_use", "Cette catégorie porte encore une sous-catégorie ou une offre.")
	case errors.Is(err, ErrInvalidParent):
		categoryError(writer, http.StatusUnprocessableEntity, "invalid_sub_category", "Une sous-catégorie est invalide, répétée, ou n’appartient pas à cette catégorie.")
	case errors.Is(err, ErrInvalidInput):
		categoryError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les informations de la catégorie sont invalides.")
	default:
		handler.internal(writer, request, operation, err)
	}
	return true
}

func (handler *Handler) internal(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "request_id", request.Header.Get("X-Request-ID"))
	categoryError(writer, http.StatusInternalServerError, "internal_error", "L’administration des catégories d’offres est temporairement indisponible.")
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
