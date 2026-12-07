package roleadministration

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
	roleCodePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{2,63}$`)
	localePattern   = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9-]{1,15}$`)
)

type Handler struct {
	repository Repository
	auth       *identity.Middleware
	logger     *slog.Logger
}

type envelope struct {
	Success bool `json:"success"`
	Data    any  `json:"data,omitempty"`
	Error   any  `json:"error,omitempty"`
	Meta    any  `json:"meta,omitempty"`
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
	mux.Handle("GET /api/v3/admin/roles", read("admin_roles_list", handler.list))
	mux.Handle("GET /api/v3/admin/role-permissions", read("admin_roles_list", handler.permissions))
	mux.Handle("GET /api/v3/admin/roles/{identifier}", read("admin_roles_list", handler.show))
	mux.Handle("POST /api/v3/admin/roles", write("admin_roles_create", handler.create))
	mux.Handle("PATCH /api/v3/admin/roles/{identifier}", write("admin_roles_edit", handler.update))
	mux.Handle("DELETE /api/v3/admin/roles/{identifier}", write("admin_roles_delete", handler.delete))
}

func (handler *Handler) list(writer http.ResponseWriter, request *http.Request) {
	values := request.URL.Query()
	page, _ := strconv.Atoi(values.Get("page"))
	perPage, _ := strconv.Atoi(values.Get("per_page"))
	query := Query{Search: strings.TrimSpace(values.Get("search")), Locale: normalizeLocale(values.Get("locale")), Page: page, PerPage: perPage}
	if utf8.RuneCountInString(query.Search) > 160 || !validLocale(query.Locale) || page < 0 || perPage < 0 || perPage > 100 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les filtres des rôles sont invalides.")
		return
	}
	result, err := handler.repository.List(request.Context(), query)
	if err != nil {
		handler.internalError(writer, request, "list administrative roles", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result.Items, Meta: map[string]any{"api_version": "v3", "pagination": result.Page}})
}

func (handler *Handler) permissions(writer http.ResponseWriter, request *http.Request) {
	audience := strings.ToLower(strings.TrimSpace(request.URL.Query().Get("audience")))
	if audience != "" && audience != "admin" && audience != "panel" {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le public des permissions est invalide.")
		return
	}
	items, err := handler.repository.Permissions(request.Context(), audience)
	if err != nil {
		handler.internalError(writer, request, "list administrative permission catalog", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: items, Meta: map[string]any{"api_version": "v3", "total": len(items)}})
}

func (handler *Handler) show(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	locale := normalizeLocale(request.URL.Query().Get("locale"))
	if uuid.Validate(identifier) != nil || !validLocale(locale) {
		writeError(writer, http.StatusNotFound, "not_found", "Rôle introuvable.")
		return
	}
	item, err := handler.repository.Find(request.Context(), identifier, locale)
	if errors.Is(err, ErrNotFound) {
		writeError(writer, http.StatusNotFound, "not_found", "Rôle introuvable.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "show administrative role", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: item, Meta: map[string]string{"api_version": "v3"}})
}

type roleInput struct {
	Version         int64    `json:"version"`
	Code            string   `json:"code"`
	Caption         string   `json:"caption"`
	Locale          string   `json:"locale"`
	IsAdministrator bool     `json:"is_administrator"`
	PermissionIDs   []string `json:"permission_ids"`
}

func (handler *Handler) create(writer http.ResponseWriter, request *http.Request) {
	input, key, ok := decodeRoleInput(writer, request, true)
	if !ok {
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Create(request.Context(), CreateCommand{ActorID: principal.ID, IdempotencyKey: key, Code: input.Code, Caption: input.Caption, Locale: input.Locale, IsAdministrator: input.IsAdministrator, PermissionIDs: input.PermissionIDs})
	if handler.mutationError(writer, request, "create administrative role", err) {
		return
	}
	writeJSON(writer, http.StatusCreated, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) update(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	input, key, ok := decodeRoleInput(writer, request, false)
	if !ok || uuid.Validate(identifier) != nil {
		if ok {
			writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La modification du rôle est invalide.")
		}
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Update(request.Context(), UpdateCommand{ActorID: principal.ID, RoleID: identifier, IdempotencyKey: key, ExpectedVersion: input.Version, Caption: input.Caption, Locale: input.Locale, IsAdministrator: input.IsAdministrator, PermissionIDs: input.PermissionIDs})
	if handler.mutationError(writer, request, "update administrative role", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) delete(writer http.ResponseWriter, request *http.Request) {
	identifier, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	var input struct {
		Version int64 `json:"version"`
	}
	if uuid.Validate(identifier) != nil || uuid.Validate(key) != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La suppression du rôle est invalide.")
		return
	}
	if !decodeJSON(writer, request, 2<<10, &input) {
		return
	}
	if input.Version < 1 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La suppression du rôle est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Delete(request.Context(), DeleteCommand{ActorID: principal.ID, RoleID: identifier, IdempotencyKey: key, ExpectedVersion: input.Version})
	if handler.mutationError(writer, request, "delete administrative role", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func decodeRoleInput(writer http.ResponseWriter, request *http.Request, creating bool) (roleInput, string, bool) {
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	var input roleInput
	if uuid.Validate(key) != nil || !decodeJSON(writer, request, 128<<10, &input) {
		if uuid.Validate(key) != nil {
			writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La clé d’idempotence du rôle est invalide.")
		}
		return input, key, false
	}
	input.Code = strings.ToLower(strings.TrimSpace(input.Code))
	input.Caption = strings.TrimSpace(input.Caption)
	input.Locale = normalizeLocale(input.Locale)
	if (!creating && input.Version < 1) || (creating && !roleCodePattern.MatchString(input.Code)) || utf8.RuneCountInString(input.Caption) < 3 || utf8.RuneCountInString(input.Caption) > 64 || !validLocale(input.Locale) || len(input.PermissionIDs) > 1000 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les informations du rôle sont invalides.")
		return input, key, false
	}
	seen := make(map[string]struct{}, len(input.PermissionIDs))
	for _, identifier := range input.PermissionIDs {
		if uuid.Validate(identifier) != nil {
			writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Une permission du rôle est invalide.")
			return input, key, false
		}
		seen[identifier] = struct{}{}
	}
	input.PermissionIDs = input.PermissionIDs[:0]
	for identifier := range seen {
		input.PermissionIDs = append(input.PermissionIDs, identifier)
	}
	return input, key, true
}

func decodeJSON(writer http.ResponseWriter, request *http.Request, maximum int64, destination any) bool {
	request.Body = http.MaxBytesReader(writer, request.Body, maximum)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le document JSON du rôle est invalide.")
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
		writeError(writer, http.StatusNotFound, "not_found", "Rôle introuvable.")
	case errors.Is(err, ErrVersionConflict):
		writeError(writer, http.StatusConflict, "version_conflict", "Le rôle a changé. Rechargez-le avant de réessayer.")
	case errors.Is(err, ErrIdempotencyConflict):
		writeError(writer, http.StatusConflict, "idempotency_conflict", "Cette clé d’idempotence est déjà utilisée pour une autre action.")
	case errors.Is(err, ErrDuplicateCode):
		writeError(writer, http.StatusConflict, "duplicate_code", "Ce code de rôle existe déjà.")
	case errors.Is(err, ErrProtectedRole):
		writeError(writer, http.StatusConflict, "protected_role", "Ce rôle système est protégé.")
	case errors.Is(err, ErrRoleInUse):
		writeError(writer, http.StatusConflict, "role_in_use", "Ce rôle est encore attribué à un ou plusieurs comptes.")
	case errors.Is(err, ErrInvalidPermissions):
		writeError(writer, http.StatusUnprocessableEntity, "invalid_permissions", "Une permission sélectionnée n’existe pas.")
	default:
		handler.internalError(writer, request, operation, err)
	}
	return true
}

func (handler *Handler) internalError(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "request_id", request.Header.Get("X-Request-ID"))
	writeError(writer, http.StatusInternalServerError, "internal_error", "L’administration des rôles est temporairement indisponible.")
}

func normalizeLocale(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return "fr"
	}
	return value
}
func validLocale(value string) bool { return localePattern.MatchString(value) }
func writeError(writer http.ResponseWriter, status int, code, message string) {
	writeJSON(writer, status, envelope{Success: false, Error: map[string]string{"code": code, "message": message}, Meta: map[string]string{"api_version": "v3"}})
}
func writeJSON(writer http.ResponseWriter, status int, payload envelope) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
