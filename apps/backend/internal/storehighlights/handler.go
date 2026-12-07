package storehighlights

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
	identifierPattern = regexp.MustCompile(`^(?:-?[1-9][0-9]{0,18}|[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})$`)
	localePattern     = regexp.MustCompile(`^[a-z]{2,3}(?:-[a-z0-9]{2,8})*$`)
)

// permissions reprend exactement les permissions Laravel : une seule par
// emplacement, partagée par la lecture et l'écriture.
var permissions = map[Placement]string{
	PlacementFeatured: "admin_store_featured_categories",
	PlacementTop:      "admin_store_top_categories",
}

type Handler struct {
	repository Repository
	auth       *identity.Middleware
	logger     *slog.Logger
}

func NewHandler(repository Repository, auth *identity.Middleware, logger *slog.Logger) *Handler {
	return &Handler{repository: repository, auth: auth, logger: logger}
}

// RegisterRoutes déclare un sous-arbre littéral par emplacement, afin que la
// permission exigée reste statique et vérifiable dans la matrice.
func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	for _, placement := range []Placement{PlacementFeatured, PlacementTop} {
		permission := permissions[placement]
		base := "/api/v3/admin/store-highlights/" + string(placement)
		read := func(next http.HandlerFunc) http.Handler {
			return handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission(permission, next)))
		}
		write := func(next http.HandlerFunc) http.Handler {
			return handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission(permission, next)))
		}
		mux.Handle("GET "+base, read(handler.list(placement)))
		mux.Handle("GET "+base+"/category-options", read(handler.categoryOptions(placement)))
		mux.Handle("GET "+base+"/{identifier}", read(handler.show(placement)))
		mux.Handle("POST "+base, write(handler.create(placement)))
		mux.Handle("PATCH "+base+"/{identifier}", write(handler.update(placement)))
		mux.Handle("DELETE "+base+"/{identifier}", write(handler.remove(placement)))
	}
}

func (handler *Handler) list(placement Placement) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		page, _ := strconv.Atoi(request.URL.Query().Get("page"))
		perPage, _ := strconv.Atoi(request.URL.Query().Get("per_page"))
		search := strings.TrimSpace(request.URL.Query().Get("search"))
		locale := normalizeLocale(request.URL.Query().Get("locale"))
		if utf8.RuneCountInString(search) > 160 || page < 0 || perPage < 0 || perPage > 100 || !localePattern.MatchString(locale) {
			highlightError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les filtres des mises en avant sont invalides.")
			return
		}
		result, err := handler.repository.List(request.Context(), Query{Placement: placement, Search: search, Locale: locale, Page: page, PerPage: perPage})
		if err != nil {
			handler.internal(writer, request, "list store highlights", err)
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result.Items, "meta": map[string]any{"api_version": "v3", "placement": placement, "pagination": result.Page}})
	}
}

func (handler *Handler) categoryOptions(placement Placement) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		locale := normalizeLocale(request.URL.Query().Get("locale"))
		if !localePattern.MatchString(locale) {
			highlightError(writer, http.StatusUnprocessableEntity, "validation_failed", "La langue est invalide.")
			return
		}
		items, err := handler.repository.CategoryOptions(request.Context(), placement, locale)
		if err != nil {
			handler.internal(writer, request, "list store highlight category options", err)
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"success": true, "data": items, "meta": map[string]any{"api_version": "v3", "placement": placement, "count": len(items)}})
	}
}

func (handler *Handler) show(placement Placement) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		identifier := strings.TrimSpace(request.PathValue("identifier"))
		locale := normalizeLocale(request.URL.Query().Get("locale"))
		if !identifierPattern.MatchString(identifier) || !localePattern.MatchString(locale) {
			highlightError(writer, http.StatusNotFound, "not_found", "Mise en avant introuvable.")
			return
		}
		item, err := handler.repository.Find(request.Context(), placement, identifier, locale)
		if errors.Is(err, ErrNotFound) {
			highlightError(writer, http.StatusNotFound, "not_found", "Mise en avant introuvable.")
			return
		}
		if err != nil {
			handler.internal(writer, request, "show store highlight", err)
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"success": true, "data": item, "meta": map[string]any{"api_version": "v3", "placement": placement}})
	}
}

type highlightInput struct {
	Version      int64  `json:"version"`
	CategoryID   string `json:"category_id"`
	Image        string `json:"image"`
	DisplayOrder int    `json:"display_order"`
}

func (handler *Handler) create(placement Placement) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		input, key, ok := decodeInput(writer, request, false)
		if !ok {
			return
		}
		principal, _ := identity.PrincipalFromContext(request.Context())
		result, err := handler.repository.Create(request.Context(), CreateCommand{ActorID: principal.ID, IdempotencyKey: key, Locale: normalizeLocale(request.URL.Query().Get("locale")), Placement: placement, Input: input.toDomain()})
		if handler.mutationError(writer, request, "create store highlight", err) {
			return
		}
		writeJSON(writer, http.StatusCreated, map[string]any{"success": true, "data": result, "meta": map[string]any{"api_version": "v3", "placement": placement}})
	}
}

func (handler *Handler) update(placement Placement) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		identifier := strings.TrimSpace(request.PathValue("identifier"))
		input, key, ok := decodeInput(writer, request, true)
		if !ok {
			return
		}
		if !identifierPattern.MatchString(identifier) {
			highlightError(writer, http.StatusUnprocessableEntity, "validation_failed", "La mise en avant est invalide.")
			return
		}
		principal, _ := identity.PrincipalFromContext(request.Context())
		result, err := handler.repository.Update(request.Context(), UpdateCommand{ActorID: principal.ID, HighlightID: identifier, IdempotencyKey: key, Locale: normalizeLocale(request.URL.Query().Get("locale")), Placement: placement, ExpectedVersion: input.Version, Input: input.toDomain()})
		if handler.mutationError(writer, request, "update store highlight", err) {
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result, "meta": map[string]any{"api_version": "v3", "placement": placement}})
	}
}

func (handler *Handler) remove(placement Placement) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		identifier, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
		if !identifierPattern.MatchString(identifier) || uuid.Validate(key) != nil {
			highlightError(writer, http.StatusUnprocessableEntity, "validation_failed", "La suppression est invalide.")
			return
		}
		var input struct {
			Version int64 `json:"version"`
		}
		if !decodeJSON(writer, request, 2048, &input) {
			return
		}
		if input.Version < 1 {
			highlightError(writer, http.StatusUnprocessableEntity, "validation_failed", "La suppression est invalide.")
			return
		}
		principal, _ := identity.PrincipalFromContext(request.Context())
		result, err := handler.repository.Delete(request.Context(), DeleteCommand{ActorID: principal.ID, HighlightID: identifier, IdempotencyKey: key, Placement: placement, ExpectedVersion: input.Version})
		if handler.mutationError(writer, request, "delete store highlight", err) {
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result, "meta": map[string]any{"api_version": "v3", "placement": placement}})
	}
}

func decodeInput(writer http.ResponseWriter, request *http.Request, updating bool) (highlightInput, string, bool) {
	var input highlightInput
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if uuid.Validate(key) != nil || !decodeJSON(writer, request, 8*1024, &input) {
		if uuid.Validate(key) != nil {
			highlightError(writer, http.StatusUnprocessableEntity, "validation_failed", "La clé d’idempotence est invalide.")
			return input, key, false
		}
		return input, key, false
	}
	input.CategoryID = strings.TrimSpace(input.CategoryID)
	input.Image = strings.TrimSpace(input.Image)
	// Laravel exigeait category_id et image. La cible garde ce plancher et
	// contrôle en plus la sûreté de la référence d'image.
	invalid := (updating && input.Version < 1) ||
		!identifierPattern.MatchString(input.CategoryID) ||
		input.Image == "" || !safeMediaReference(input.Image) ||
		input.DisplayOrder < 0 || input.DisplayOrder > 1_000_000
	if invalid {
		highlightError(writer, http.StatusUnprocessableEntity, "validation_failed", "La catégorie ou l’image de la mise en avant est invalide.")
		return input, key, false
	}
	return input, key, true
}

func (input highlightInput) toDomain() Input {
	return Input{CategoryID: input.CategoryID, Image: input.Image, DisplayOrder: input.DisplayOrder}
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
	parsed, err := url.Parse(value)
	if err != nil {
		return false
	}
	return parsed.Scheme == "" || parsed.Scheme == "http" || parsed.Scheme == "https"
}

func decodeJSON(writer http.ResponseWriter, request *http.Request, maximum int64, destination any) bool {
	request.Body = http.MaxBytesReader(writer, request.Body, maximum)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		highlightError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le document JSON est invalide.")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		highlightError(writer, http.StatusUnprocessableEntity, "validation_failed", "Un seul document JSON est accepté.")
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
		highlightError(writer, http.StatusNotFound, "not_found", "Mise en avant introuvable.")
	case errors.Is(err, ErrVersionConflict):
		highlightError(writer, http.StatusConflict, "version_conflict", "La mise en avant a changé. Rechargez-la.")
	case errors.Is(err, ErrIdempotencyConflict):
		highlightError(writer, http.StatusConflict, "idempotency_conflict", "Cette clé est déjà utilisée pour une autre action.")
	case errors.Is(err, ErrDuplicateCategory):
		highlightError(writer, http.StatusConflict, "duplicate_category", "Cette catégorie est déjà mise en avant pour cet emplacement.")
	case errors.Is(err, ErrInvalidCategory):
		highlightError(writer, http.StatusUnprocessableEntity, "invalid_category", "La catégorie boutique sélectionnée est introuvable.")
	default:
		handler.internal(writer, request, operation, err)
	}
	return true
}

func (handler *Handler) internal(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "request_id", request.Header.Get("X-Request-ID"))
	highlightError(writer, http.StatusInternalServerError, "internal_error", "L’administration des mises en avant est temporairement indisponible.")
}

func highlightError(writer http.ResponseWriter, status int, code, message string) {
	writeJSON(writer, status, map[string]any{"success": false, "error": map[string]string{"code": code, "message": message}, "meta": map[string]string{"api_version": "v3"}})
}

func writeJSON(writer http.ResponseWriter, status int, payload any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
