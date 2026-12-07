package jobreferentials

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
	entryIdentifierPattern = regexp.MustCompile(`^(?:-?[1-9][0-9]{0,18}|[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})$`)
	entryLocalePattern     = regexp.MustCompile(`^[a-z]{2,3}(?:-[a-z0-9]{2,8})*$`)
)

type Handler struct {
	repository Repository
	auth       *identity.Middleware
	logger     *slog.Logger
}

func NewHandler(repository Repository, auth *identity.Middleware, logger *slog.Logger) *Handler {
	return &Handler{repository: repository, auth: auth, logger: logger}
}

// RegisterRoutes expose les deux référentiels sous deux préfixes, chacun
// derrière sa propre permission : la source en avait deux, la cible ne les
// mélange pas.
func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	for _, kind := range Kinds() {
		current := kind
		bind := func(next func(http.ResponseWriter, *http.Request, Kind)) http.Handler {
			return identity.RequireVerified(identity.RequirePermission(current.Permission,
				http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) { next(writer, request, current) })))
		}
		read := func(next func(http.ResponseWriter, *http.Request, Kind)) http.Handler {
			return handler.auth.RequireSession(bind(next))
		}
		write := func(next func(http.ResponseWriter, *http.Request, Kind)) http.Handler {
			return handler.auth.RequireMutation(bind(next))
		}
		prefix := "/api/v3/admin/job-" + kind.Slug
		mux.Handle("GET "+prefix, read(handler.list))
		mux.Handle("GET "+prefix+"/{identifier}", read(handler.show))
		mux.Handle("POST "+prefix, write(handler.create))
		mux.Handle("PATCH "+prefix+"/{identifier}", write(handler.update))
		mux.Handle("DELETE "+prefix+"/{identifier}", write(handler.delete))
	}
}

func (handler *Handler) list(writer http.ResponseWriter, request *http.Request, kind Kind) {
	input := request.URL.Query()
	page, _ := strconv.Atoi(input.Get("page"))
	perPage, _ := strconv.Atoi(input.Get("per_page"))
	search := strings.TrimSpace(input.Get("search"))
	locale := normalizeLocale(input.Get("locale"))
	if utf8.RuneCountInString(search) > 160 || page < 0 || perPage < 0 || perPage > 100 ||
		!entryLocalePattern.MatchString(locale) {
		entryError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les filtres du référentiel sont invalides.")
		return
	}
	result, err := handler.repository.List(request.Context(), kind, Query{Search: search, Locale: locale, Page: page, PerPage: perPage})
	if err != nil {
		handler.internal(writer, request, "list job referential", err)
		return
	}
	writeEntryJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result.Items,
		"meta": map[string]any{"api_version": "v3", "referential": kind.Slug,
			"pagination": result.Page, "summary": result.Summary}})
}

func (handler *Handler) show(writer http.ResponseWriter, request *http.Request, kind Kind) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	locale := normalizeLocale(request.URL.Query().Get("locale"))
	if !entryIdentifierPattern.MatchString(identifier) || !entryLocalePattern.MatchString(locale) {
		entryError(writer, http.StatusNotFound, "not_found", "Entrée introuvable.")
		return
	}
	item, err := handler.repository.Find(request.Context(), kind, identifier, locale)
	if errors.Is(err, ErrNotFound) {
		entryError(writer, http.StatusNotFound, "not_found", "Entrée introuvable.")
		return
	}
	if err != nil {
		handler.internal(writer, request, "show job referential entry", err)
		return
	}
	writeEntryJSON(writer, http.StatusOK, map[string]any{"success": true, "data": item,
		"meta": map[string]string{"api_version": "v3", "referential": kind.Slug}})
}

type entryInput struct {
	Version  int64  `json:"version"`
	Locale   string `json:"locale"`
	IconPath string `json:"icon_path"`
	Active   bool   `json:"active"`
	Title    string `json:"title"`
}

func (handler *Handler) create(writer http.ResponseWriter, request *http.Request, kind Kind) {
	input, key, ok := decodeEntryInput(writer, request, false)
	if !ok {
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Create(request.Context(), kind,
		CreateCommand{ActorID: principal.ID, IdempotencyKey: key, Input: input.toDomain()})
	if handler.mutationError(writer, request, "create job referential entry", err) {
		return
	}
	writeEntryJSON(writer, http.StatusCreated, map[string]any{"success": true, "data": result,
		"meta": map[string]string{"api_version": "v3", "referential": kind.Slug}})
}

func (handler *Handler) update(writer http.ResponseWriter, request *http.Request, kind Kind) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	input, key, ok := decodeEntryInput(writer, request, true)
	if !ok {
		return
	}
	if !entryIdentifierPattern.MatchString(identifier) {
		entryError(writer, http.StatusUnprocessableEntity, "validation_failed", "L’entrée est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Update(request.Context(), kind, UpdateCommand{ActorID: principal.ID,
		EntryID: identifier, IdempotencyKey: key, ExpectedVersion: input.Version, Input: input.toDomain()})
	if handler.mutationError(writer, request, "update job referential entry", err) {
		return
	}
	writeEntryJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result,
		"meta": map[string]string{"api_version": "v3", "referential": kind.Slug}})
}

func (handler *Handler) delete(writer http.ResponseWriter, request *http.Request, kind Kind) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !entryIdentifierPattern.MatchString(identifier) || uuid.Validate(key) != nil {
		entryError(writer, http.StatusUnprocessableEntity, "validation_failed", "La suppression est invalide.")
		return
	}
	var input struct {
		Version int64 `json:"version"`
	}
	if !decodeEntryJSON(writer, request, 2048, &input) {
		return
	}
	if input.Version < 1 {
		entryError(writer, http.StatusUnprocessableEntity, "validation_failed", "La suppression est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Delete(request.Context(), kind, DeleteCommand{ActorID: principal.ID,
		EntryID: identifier, IdempotencyKey: key, ExpectedVersion: input.Version})
	if handler.mutationError(writer, request, "delete job referential entry", err) {
		return
	}
	writeEntryJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result,
		"meta": map[string]string{"api_version": "v3", "referential": kind.Slug}})
}

func decodeEntryInput(writer http.ResponseWriter, request *http.Request, updating bool) (entryInput, string, bool) {
	var input entryInput
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if uuid.Validate(key) != nil {
		entryError(writer, http.StatusUnprocessableEntity, "validation_failed", "La clé d’idempotence est invalide.")
		return input, key, false
	}
	if !decodeEntryJSON(writer, request, 8*1024, &input) {
		return input, key, false
	}
	input.Locale = normalizeLocale(input.Locale)
	input.Title = strings.TrimSpace(input.Title)
	input.IconPath = strings.TrimSpace(input.IconPath)
	if (updating && input.Version < 1) || !entryLocalePattern.MatchString(input.Locale) ||
		utf8.RuneCountInString(input.Title) < 3 || utf8.RuneCountInString(input.Title) > 255 ||
		input.IconPath == "" || utf8.RuneCountInString(input.IconPath) > 255 {
		entryError(writer, http.StatusUnprocessableEntity, "validation_failed",
			"Les informations de l’entrée sont invalides : un titre de 3 à 255 caractères et une icône sont exigés.")
		return input, key, false
	}
	return input, key, true
}

func (input entryInput) toDomain() Input {
	return Input{Locale: input.Locale, IconPath: input.IconPath, Active: input.Active, Title: input.Title}
}

func decodeEntryJSON(writer http.ResponseWriter, request *http.Request, maximum int64, destination any) bool {
	request.Body = http.MaxBytesReader(writer, request.Body, maximum)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		entryError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le document JSON est invalide.")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		entryError(writer, http.StatusUnprocessableEntity, "validation_failed", "Un seul document JSON est accepté.")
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
		entryError(writer, http.StatusNotFound, "not_found", "Entrée introuvable.")
	case errors.Is(err, ErrVersionConflict):
		entryError(writer, http.StatusConflict, "version_conflict", "L’entrée a changé. Rechargez-la.")
	case errors.Is(err, ErrIdempotencyConflict):
		entryError(writer, http.StatusConflict, "idempotency_conflict", "Cette clé est déjà utilisée pour une autre action.")
	case errors.Is(err, ErrEntryInUse):
		entryError(writer, http.StatusConflict, "referential_in_use", "Des offres portent encore cette entrée.")
	case errors.Is(err, ErrDuplicateTitle):
		entryError(writer, http.StatusConflict, "duplicate_title", "Ce titre est déjà utilisé dans cette langue.")
	case errors.Is(err, ErrInvalidInput):
		entryError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les informations de l’entrée sont invalides.")
	default:
		handler.internal(writer, request, operation, err)
	}
	return true
}

func (handler *Handler) internal(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "request_id", request.Header.Get("X-Request-ID"))
	entryError(writer, http.StatusInternalServerError, "internal_error", "Le référentiel des offres est temporairement indisponible.")
}

func entryError(writer http.ResponseWriter, status int, code, message string) {
	writeEntryJSON(writer, status, map[string]any{"success": false,
		"error": map[string]string{"code": code, "message": message},
		"meta":  map[string]string{"api_version": "v3"}})
}

func writeEntryJSON(writer http.ResponseWriter, status int, payload any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
