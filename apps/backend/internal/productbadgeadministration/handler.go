package productbadgeadministration

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"lms.local/platform/internal/identity"
)

var colorPattern = regexp.MustCompile(`^#[0-9A-Fa-f]{6}([0-9A-Fa-f]{2})?$`)
var localePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{1,15}$`)

type Handler struct {
	repository Repository
	auth       *identity.Middleware
	logger     *slog.Logger
}
type envelope struct {
	Success bool `json:"success"`
	Data    any  `json:"data,omitempty"`
	Meta    any  `json:"meta,omitempty"`
	Error   any  `json:"error,omitempty"`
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
	mux.Handle("GET /api/v3/admin/product-badges", read("admin_product_badges_lists", handler.list))
	mux.Handle("POST /api/v3/admin/product-badges", write("admin_product_badges_create", handler.create))
	mux.Handle("GET /api/v3/admin/product-badges/content-options", read("admin_product_badges_create", handler.options))
	mux.Handle("GET /api/v3/admin/product-badges/{badgeID}", read("admin_product_badges_lists", handler.show))
	mux.Handle("PATCH /api/v3/admin/product-badges/{badgeID}", write("admin_product_badges_edit", handler.update))
	mux.Handle("DELETE /api/v3/admin/product-badges/{badgeID}", write("admin_product_badges_delete", handler.delete))
	mux.Handle("POST /api/v3/admin/product-badges/{badgeID}/contents", write("admin_product_badges_create", handler.addContent))
	mux.Handle("DELETE /api/v3/admin/product-badges/{badgeID}/contents/{contentID}", write("admin_product_badges_create", handler.deleteContent))
}

func (handler *Handler) list(writer http.ResponseWriter, request *http.Request) {
	values := request.URL.Query()
	page, _ := strconv.Atoi(values.Get("page"))
	perPage, _ := strconv.Atoi(values.Get("per_page"))
	search := strings.TrimSpace(values.Get("search"))
	locale := normalizeLocale(values.Get("locale"))
	var enabled *bool
	if raw := values.Get("enabled"); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les filtres sont invalides.")
			return
		}
		enabled = &parsed
	}
	if utf8.RuneCountInString(search) > 160 || !localePattern.MatchString(locale) || page < 0 || perPage < 0 || perPage > 100 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les filtres sont invalides.")
		return
	}
	result, err := handler.repository.List(request.Context(), Query{Search: search, Locale: locale, Enabled: enabled, Page: page, PerPage: perPage})
	if err != nil {
		handler.internal(writer, request, "list product badges", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result.Items, Meta: map[string]any{"api_version": "v3", "pagination": result.Page, "content_types": ContentTypes}})
}
func (handler *Handler) show(writer http.ResponseWriter, request *http.Request) {
	id := request.PathValue("badgeID")
	locale := normalizeLocale(request.URL.Query().Get("locale"))
	if uuid.Validate(id) != nil || !localePattern.MatchString(locale) {
		writeError(writer, http.StatusNotFound, "not_found", "Badge produit introuvable.")
		return
	}
	item, err := handler.repository.Find(request.Context(), id, locale)
	if errors.Is(err, ErrNotFound) {
		writeError(writer, http.StatusNotFound, "not_found", "Badge produit introuvable.")
		return
	}
	if err != nil {
		handler.internal(writer, request, "show product badge", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: item, Meta: map[string]string{"api_version": "v3"}})
}

type badgeInput struct {
	Version    int64      `json:"version"`
	Title      string     `json:"title"`
	Icon       string     `json:"icon"`
	Color      string     `json:"color"`
	Background string     `json:"background"`
	Enabled    bool       `json:"enabled"`
	Locale     string     `json:"locale"`
	StartsAt   *time.Time `json:"starts_at"`
	EndsAt     *time.Time `json:"ends_at"`
}

func (handler *Handler) create(writer http.ResponseWriter, request *http.Request) {
	input, key, ok := decodeBadge(writer, request, false)
	if !ok {
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Create(request.Context(), CreateCommand{ActorID: principal.ID, IdempotencyKey: key, Input: toInput(input)})
	if handler.mutationError(writer, request, "create product badge", err) {
		return
	}
	writeJSON(writer, http.StatusCreated, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}
func (handler *Handler) update(writer http.ResponseWriter, request *http.Request) {
	id := request.PathValue("badgeID")
	input, key, ok := decodeBadge(writer, request, true)
	if !ok {
		return
	}
	if uuid.Validate(id) != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La modification est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Update(request.Context(), UpdateCommand{ActorID: principal.ID, BadgeID: id, IdempotencyKey: key, ExpectedVersion: input.Version, Input: toInput(input)})
	if handler.mutationError(writer, request, "update product badge", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}
func (handler *Handler) delete(writer http.ResponseWriter, request *http.Request) {
	id, key := request.PathValue("badgeID"), request.Header.Get("Idempotency-Key")
	var input struct {
		Version int64 `json:"version"`
	}
	if uuid.Validate(id) != nil || uuid.Validate(key) != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La suppression est invalide.")
		return
	}
	if !decodeJSON(writer, request, 2048, &input) {
		return
	}
	if input.Version < 1 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La suppression est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Delete(request.Context(), DeleteCommand{ActorID: principal.ID, BadgeID: id, IdempotencyKey: key, ExpectedVersion: input.Version})
	if handler.mutationError(writer, request, "delete product badge", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) options(writer http.ResponseWriter, request *http.Request) {
	kind := strings.TrimSpace(request.URL.Query().Get("type"))
	search := strings.TrimSpace(request.URL.Query().Get("search"))
	locale := normalizeLocale(request.URL.Query().Get("locale"))
	if !validContentType(kind) || utf8.RuneCountInString(search) > 160 || !localePattern.MatchString(locale) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La recherche de contenus est invalide.")
		return
	}
	items, err := handler.repository.Options(request.Context(), kind, search, locale)
	if err != nil {
		handler.internal(writer, request, "list product badge content options", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: items, Meta: map[string]string{"api_version": "v3"}})
}
func (handler *Handler) addContent(writer http.ResponseWriter, request *http.Request) {
	badgeID, key := request.PathValue("badgeID"), request.Header.Get("Idempotency-Key")
	var input struct {
		Type     string `json:"type"`
		TargetID string `json:"target_public_id"`
	}
	if uuid.Validate(badgeID) != nil || uuid.Validate(key) != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "L’association est invalide.")
		return
	}
	if !decodeJSON(writer, request, 4096, &input) {
		return
	}
	input.Type = strings.TrimSpace(input.Type)
	if !validContentType(input.Type) || uuid.Validate(input.TargetID) != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le contenu sélectionné est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.AddContent(request.Context(), ContentCommand{ActorID: principal.ID, BadgeID: badgeID, IdempotencyKey: key, Type: input.Type, TargetID: input.TargetID})
	if handler.mutationError(writer, request, "add product badge content", err) {
		return
	}
	writeJSON(writer, http.StatusCreated, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}
func (handler *Handler) deleteContent(writer http.ResponseWriter, request *http.Request) {
	badgeID, contentID, key := request.PathValue("badgeID"), request.PathValue("contentID"), request.Header.Get("Idempotency-Key")
	if uuid.Validate(badgeID) != nil || uuid.Validate(contentID) != nil || uuid.Validate(key) != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le retrait du contenu est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.DeleteContent(request.Context(), DeleteContentCommand{ActorID: principal.ID, BadgeID: badgeID, ContentID: contentID, IdempotencyKey: key})
	if handler.mutationError(writer, request, "delete product badge content", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func decodeBadge(writer http.ResponseWriter, request *http.Request, updating bool) (badgeInput, string, bool) {
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	var input badgeInput
	if uuid.Validate(key) != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La clé d’idempotence est invalide.")
		return input, key, false
	}
	if !decodeJSON(writer, request, 16384, &input) {
		return input, key, false
	}
	input.Title = strings.TrimSpace(input.Title)
	input.Icon = strings.TrimSpace(input.Icon)
	input.Color = strings.ToUpper(strings.TrimSpace(input.Color))
	input.Background = strings.ToUpper(strings.TrimSpace(input.Background))
	input.Locale = normalizeLocale(input.Locale)
	invalidDate := input.StartsAt != nil && input.EndsAt != nil && !input.EndsAt.After(*input.StartsAt)
	if (updating && input.Version < 1) || utf8.RuneCountInString(input.Title) < 2 || utf8.RuneCountInString(input.Title) > 160 || len(input.Icon) > 255 || strings.ContainsAny(input.Icon, "\r\n\x00\"'\\()") || !colorPattern.MatchString(input.Color) || !colorPattern.MatchString(input.Background) || !localePattern.MatchString(input.Locale) || invalidDate {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les informations du badge produit sont invalides.")
		return input, key, false
	}
	return input, key, true
}
func toInput(input badgeInput) BadgeInput {
	return BadgeInput{Title: input.Title, Icon: input.Icon, Color: input.Color, Background: input.Background, Enabled: input.Enabled, Locale: input.Locale, StartsAt: input.StartsAt, EndsAt: input.EndsAt}
}
func validContentType(value string) bool {
	for _, candidate := range ContentTypes {
		if value == candidate {
			return true
		}
	}
	return false
}
func normalizeLocale(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return "fr"
	}
	return value
}
func decodeJSON(writer http.ResponseWriter, request *http.Request, maximum int64, destination any) bool {
	request.Body = http.MaxBytesReader(writer, request.Body, maximum)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le document JSON est invalide.")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Un seul document JSON est accepté.")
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
		writeError(writer, http.StatusNotFound, "not_found", "Badge produit introuvable.")
	case errors.Is(err, ErrContentNotFound):
		writeError(writer, http.StatusNotFound, "content_not_found", "Association introuvable.")
	case errors.Is(err, ErrTargetNotFound):
		writeError(writer, http.StatusNotFound, "target_not_found", "Contenu cible introuvable.")
	case errors.Is(err, ErrDuplicateContent):
		writeError(writer, http.StatusConflict, "duplicate_content", "Ce contenu possède déjà ce badge.")
	case errors.Is(err, ErrVersionConflict):
		writeError(writer, http.StatusConflict, "version_conflict", "Le badge a changé. Rechargez-le.")
	case errors.Is(err, ErrIdempotencyConflict):
		writeError(writer, http.StatusConflict, "idempotency_conflict", "Cette clé est déjà utilisée pour une autre action.")
	default:
		handler.internal(writer, request, operation, err)
	}
	return true
}
func (handler *Handler) internal(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "request_id", request.Header.Get("X-Request-ID"))
	writeError(writer, http.StatusInternalServerError, "internal_error", "L’administration des badges produits est temporairement indisponible.")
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
