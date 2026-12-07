package storespecifications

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
	identifierPattern = regexp.MustCompile(`^(?:-?[1-9][0-9]{0,18}|[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})$`)
	localePattern     = regexp.MustCompile(`^[a-z]{2,3}(?:-[a-z0-9]{2,8})*$`)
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
	// Laravel nommait la permission de liste `admin_store_specifications`, sans
	// suffixe. La cible la reprend telle quelle.
	mux.Handle("GET /api/v3/admin/store-specifications", read("admin_store_specifications", handler.list))
	mux.Handle("GET /api/v3/admin/store-specifications/category-options", read("admin_store_specifications_create", handler.categoryOptions))
	mux.Handle("GET /api/v3/admin/store-specifications/{identifier}", read("admin_store_specifications_edit", handler.show))
	mux.Handle("POST /api/v3/admin/store-specifications", write("admin_store_specifications_create", handler.create))
	mux.Handle("PATCH /api/v3/admin/store-specifications/{identifier}", write("admin_store_specifications_edit", handler.update))
	mux.Handle("DELETE /api/v3/admin/store-specifications/{identifier}", write("admin_store_specifications_delete", handler.delete))
}

func (handler *Handler) list(writer http.ResponseWriter, request *http.Request) {
	page, _ := strconv.Atoi(request.URL.Query().Get("page"))
	perPage, _ := strconv.Atoi(request.URL.Query().Get("per_page"))
	search := strings.TrimSpace(request.URL.Query().Get("search"))
	category := strings.TrimSpace(request.URL.Query().Get("category"))
	inputType := strings.TrimSpace(request.URL.Query().Get("input_type"))
	locale := normalizeLocale(request.URL.Query().Get("locale"))
	validCategory := category == "" || identifierPattern.MatchString(category)
	validInput := inputType == "" || inputType == InputTextarea || inputType == InputMultiValue
	if utf8.RuneCountInString(search) > 160 || page < 0 || perPage < 0 || perPage > 100 || !localePattern.MatchString(locale) || !validCategory || !validInput {
		specificationError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les filtres des spécifications sont invalides.")
		return
	}
	result, err := handler.repository.List(request.Context(), Query{Search: search, CategoryID: category, InputType: inputType, Locale: locale, Page: page, PerPage: perPage})
	if err != nil {
		handler.internal(writer, request, "list store specifications", err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result.Items, "meta": map[string]any{"api_version": "v3", "pagination": result.Page}})
}

func (handler *Handler) categoryOptions(writer http.ResponseWriter, request *http.Request) {
	locale := normalizeLocale(request.URL.Query().Get("locale"))
	if !localePattern.MatchString(locale) {
		specificationError(writer, http.StatusUnprocessableEntity, "validation_failed", "La langue est invalide.")
		return
	}
	items, err := handler.repository.CategoryOptions(request.Context(), locale)
	if err != nil {
		handler.internal(writer, request, "list store specification category options", err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"success": true, "data": items, "meta": map[string]any{"api_version": "v3", "count": len(items)}})
}

func (handler *Handler) show(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	locale := normalizeLocale(request.URL.Query().Get("locale"))
	if !identifierPattern.MatchString(identifier) || !localePattern.MatchString(locale) {
		specificationError(writer, http.StatusNotFound, "not_found", "Spécification introuvable.")
		return
	}
	item, err := handler.repository.Find(request.Context(), identifier, locale)
	if errors.Is(err, ErrNotFound) {
		specificationError(writer, http.StatusNotFound, "not_found", "Spécification introuvable.")
		return
	}
	if err != nil {
		handler.internal(writer, request, "show store specification", err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"success": true, "data": item, "meta": map[string]string{"api_version": "v3"}})
}

type specificationInput struct {
	Version     int64             `json:"version"`
	InputType   string            `json:"input_type"`
	Locale      string            `json:"locale"`
	Title       string            `json:"title"`
	Categories  []string          `json:"categories"`
	MultiValues []MultiValueInput `json:"multi_values"`
}

func (handler *Handler) create(writer http.ResponseWriter, request *http.Request) {
	input, key, ok := decodeInput(writer, request, false)
	if !ok {
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Create(request.Context(), CreateCommand{ActorID: principal.ID, IdempotencyKey: key, Input: input.toDomain()})
	if handler.mutationError(writer, request, "create store specification", err) {
		return
	}
	writeJSON(writer, http.StatusCreated, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}

func (handler *Handler) update(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	input, key, ok := decodeInput(writer, request, true)
	if !ok {
		return
	}
	if !identifierPattern.MatchString(identifier) {
		specificationError(writer, http.StatusUnprocessableEntity, "validation_failed", "La spécification est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Update(request.Context(), UpdateCommand{ActorID: principal.ID, SpecificationID: identifier, IdempotencyKey: key, ExpectedVersion: input.Version, Input: input.toDomain()})
	if handler.mutationError(writer, request, "update store specification", err) {
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}

func (handler *Handler) delete(writer http.ResponseWriter, request *http.Request) {
	identifier, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !identifierPattern.MatchString(identifier) || uuid.Validate(key) != nil {
		specificationError(writer, http.StatusUnprocessableEntity, "validation_failed", "La suppression est invalide.")
		return
	}
	var input struct {
		Version int64 `json:"version"`
	}
	if !decodeJSON(writer, request, 2048, &input) {
		return
	}
	if input.Version < 1 {
		specificationError(writer, http.StatusUnprocessableEntity, "validation_failed", "La suppression est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Delete(request.Context(), DeleteCommand{ActorID: principal.ID, SpecificationID: identifier, IdempotencyKey: key, ExpectedVersion: input.Version})
	if handler.mutationError(writer, request, "delete store specification", err) {
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}

func decodeInput(writer http.ResponseWriter, request *http.Request, updating bool) (specificationInput, string, bool) {
	var input specificationInput
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if uuid.Validate(key) != nil || !decodeJSON(writer, request, 64*1024, &input) {
		if uuid.Validate(key) != nil {
			specificationError(writer, http.StatusUnprocessableEntity, "validation_failed", "La clé d’idempotence est invalide.")
		}
		return input, key, false
	}
	input.InputType = strings.ToLower(strings.TrimSpace(input.InputType))
	input.Locale = normalizeLocale(input.Locale)
	input.Title = strings.TrimSpace(input.Title)
	validType := input.InputType == InputTextarea || input.InputType == InputMultiValue
	// Une contradiction dans le document est un défaut de saisie (422), à la
	// différence d'un conflit avec ce qu'un produit a déjà renseigné (409).
	contradictoryValues := (input.InputType == InputMultiValue && len(input.MultiValues) == 0) ||
		(input.InputType == InputTextarea && len(input.MultiValues) > 0)
	invalid := (updating && input.Version < 1) || !validType || !localePattern.MatchString(input.Locale) ||
		utf8.RuneCountInString(input.Title) < 2 || utf8.RuneCountInString(input.Title) > 255 ||
		len(input.Categories) == 0 || len(input.Categories) > 64 || len(input.MultiValues) > 200 ||
		contradictoryValues
	if !invalid {
		for _, category := range input.Categories {
			if !identifierPattern.MatchString(strings.TrimSpace(category)) {
				invalid = true
				break
			}
		}
	}
	if !invalid {
		for _, value := range input.MultiValues {
			title := strings.TrimSpace(value.Title)
			if title == "" || utf8.RuneCountInString(title) > 255 || (value.PublicID != "" && uuid.Validate(value.PublicID) != nil) {
				invalid = true
				break
			}
		}
	}
	if invalid {
		specificationError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les informations de la spécification sont invalides.")
		return input, key, false
	}
	return input, key, true
}

func (input specificationInput) toDomain() Input {
	values := make([]MultiValueInput, 0, len(input.MultiValues))
	for _, value := range input.MultiValues {
		values = append(values, MultiValueInput{PublicID: strings.TrimSpace(value.PublicID), Title: strings.TrimSpace(value.Title)})
	}
	return Input{InputType: input.InputType, Locale: input.Locale, Title: input.Title, CategoryIDs: input.Categories, MultiValues: values}
}

func decodeJSON(writer http.ResponseWriter, request *http.Request, maximum int64, destination any) bool {
	request.Body = http.MaxBytesReader(writer, request.Body, maximum)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		specificationError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le document JSON est invalide.")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		specificationError(writer, http.StatusUnprocessableEntity, "validation_failed", "Un seul document JSON est accepté.")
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
		specificationError(writer, http.StatusNotFound, "not_found", "Spécification introuvable.")
	case errors.Is(err, ErrVersionConflict):
		specificationError(writer, http.StatusConflict, "version_conflict", "La spécification a changé. Rechargez-la.")
	case errors.Is(err, ErrIdempotencyConflict):
		specificationError(writer, http.StatusConflict, "idempotency_conflict", "Cette clé est déjà utilisée pour une autre action.")
	case errors.Is(err, ErrInvalidCategory):
		specificationError(writer, http.StatusUnprocessableEntity, "invalid_category", "Au moins une catégorie boutique valide est exigée.")
	case errors.Is(err, ErrInvalidMultiValue):
		specificationError(writer, http.StatusUnprocessableEntity, "invalid_multi_value", "Une valeur est invalide ou n’appartient pas à cette spécification.")
	case errors.Is(err, ErrInputTypeMismatch):
		specificationError(writer, http.StatusConflict, "input_type_mismatch", "Le type d’entrée ne correspond pas aux valeurs déclarées ou à celles déjà renseignées par un produit.")
	case errors.Is(err, ErrSpecificationInUse):
		specificationError(writer, http.StatusConflict, "specification_in_use", "Cette spécification ou l’une de ses valeurs est encore renseignée par un produit.")
	default:
		handler.internal(writer, request, operation, err)
	}
	return true
}

func (handler *Handler) internal(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "request_id", request.Header.Get("X-Request-ID"))
	specificationError(writer, http.StatusInternalServerError, "internal_error", "L’administration des spécifications est temporairement indisponible.")
}

func specificationError(writer http.ResponseWriter, status int, code, message string) {
	writeJSON(writer, status, map[string]any{"success": false, "error": map[string]string{"code": code, "message": message}, "meta": map[string]string{"api_version": "v3"}})
}

func writeJSON(writer http.ResponseWriter, status int, payload any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
