package badgeadministration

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
	"unicode/utf8"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

var localePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{1,15}$`)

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
	read := func(next http.HandlerFunc) http.Handler {
		return handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission("admin_users_badges", next)))
	}
	write := func(permission string, next http.HandlerFunc) http.Handler {
		return handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission(permission, next)))
	}
	mux.Handle("GET /api/v3/admin/badges", read(handler.list))
	mux.Handle("GET /api/v3/admin/badges/{identifier}", read(handler.show))
	mux.Handle("POST /api/v3/admin/badges", write("admin_users_badges", handler.create))
	mux.Handle("PATCH /api/v3/admin/badges/{identifier}", write("admin_users_badges_edit", handler.update))
	mux.Handle("DELETE /api/v3/admin/badges/{identifier}", write("admin_users_badges_delete", handler.delete))
	mux.Handle("GET /api/v3/admin/account-badges/{accountID}", readWithPermission(handler, "admin_users_edit", handler.listAccountBadges))
	mux.Handle("POST /api/v3/admin/account-badges/{accountID}", write("admin_users_edit", handler.awardBadge))
	mux.Handle("DELETE /api/v3/admin/account-badges/{accountID}/{awardID}", write("admin_users_edit", handler.revokeAward))
}

func readWithPermission(handler *Handler, permission string, next http.HandlerFunc) http.Handler {
	return handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission(permission, next)))
}

func (handler *Handler) list(writer http.ResponseWriter, request *http.Request) {
	values := request.URL.Query()
	page, _ := strconv.Atoi(values.Get("page"))
	perPage, _ := strconv.Atoi(values.Get("per_page"))
	query := Query{
		Search: strings.TrimSpace(values.Get("search")), Type: strings.TrimSpace(values.Get("type")),
		Locale: normalizeLocale(values.Get("locale")), Page: page, PerPage: perPage,
	}
	if utf8.RuneCountInString(query.Search) > 160 || !validType(query.Type, true) || !localePattern.MatchString(query.Locale) || page < 0 || perPage < 0 || perPage > 100 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les filtres des badges sont invalides.")
		return
	}
	result, err := handler.repository.List(request.Context(), query)
	if err != nil {
		handler.internalError(writer, request, "list badge definitions", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result.Items, Meta: map[string]any{
		"api_version": "v3", "pagination": result.Page, "types": Types,
	}})
}

func (handler *Handler) show(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	locale := normalizeLocale(request.URL.Query().Get("locale"))
	if uuid.Validate(identifier) != nil || !localePattern.MatchString(locale) {
		writeError(writer, http.StatusNotFound, "not_found", "Badge introuvable.")
		return
	}
	item, err := handler.repository.Find(request.Context(), identifier, locale)
	if errors.Is(err, ErrNotFound) {
		writeError(writer, http.StatusNotFound, "not_found", "Badge introuvable.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "show badge definition", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: item, Meta: map[string]string{"api_version": "v3"}})
}

type badgeInput struct {
	Version       int64  `json:"version"`
	Type          string `json:"type"`
	Title         string `json:"title"`
	Description   string `json:"description"`
	ImagePath     string `json:"image"`
	Locale        string `json:"locale"`
	ConditionFrom int64  `json:"condition_from"`
	ConditionTo   int64  `json:"condition_to"`
	RewardScore   *int   `json:"reward_score"`
}

func (handler *Handler) create(writer http.ResponseWriter, request *http.Request) {
	input, key, ok := decodeBadgeInput(writer, request, true)
	if !ok {
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Create(request.Context(), CreateCommand{
		ActorID: principal.ID, IdempotencyKey: key, Type: input.Type, Title: input.Title,
		Description: input.Description, ImagePath: input.ImagePath, Locale: input.Locale,
		ConditionFrom: input.ConditionFrom, ConditionTo: input.ConditionTo, RewardScore: input.RewardScore,
	})
	if handler.mutationError(writer, request, "create badge definition", err) {
		return
	}
	writeJSON(writer, http.StatusCreated, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) update(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	input, key, ok := decodeBadgeInput(writer, request, false)
	if !ok {
		return
	}
	if uuid.Validate(identifier) != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La modification du badge est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Update(request.Context(), UpdateCommand{
		ActorID: principal.ID, BadgeID: identifier, IdempotencyKey: key, ExpectedVersion: input.Version,
		Title: input.Title, Description: input.Description, ImagePath: input.ImagePath, Locale: input.Locale,
		ConditionFrom: input.ConditionFrom, ConditionTo: input.ConditionTo, RewardScore: input.RewardScore,
	})
	if handler.mutationError(writer, request, "update badge definition", err) {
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
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La suppression du badge est invalide.")
		return
	}
	if !decodeJSON(writer, request, 2<<10, &input) {
		return
	}
	if input.Version < 1 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La suppression du badge est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Delete(request.Context(), DeleteCommand{ActorID: principal.ID, BadgeID: identifier, IdempotencyKey: key, ExpectedVersion: input.Version})
	if handler.mutationError(writer, request, "delete badge definition", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) listAccountBadges(writer http.ResponseWriter, request *http.Request) {
	accountID := strings.TrimSpace(request.PathValue("accountID"))
	locale := normalizeLocale(request.URL.Query().Get("locale"))
	if uuid.Validate(accountID) != nil || !localePattern.MatchString(locale) {
		writeError(writer, http.StatusNotFound, "not_found", "Compte introuvable.")
		return
	}
	result, err := handler.repository.ListAccountBadges(request.Context(), accountID, locale)
	if errors.Is(err, ErrAccountNotFound) {
		writeError(writer, http.StatusNotFound, "not_found", "Compte introuvable.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "list account badges", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) awardBadge(writer http.ResponseWriter, request *http.Request) {
	accountID, key := strings.TrimSpace(request.PathValue("accountID")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	var input struct {
		BadgeID string `json:"badge_id"`
	}
	if uuid.Validate(accountID) != nil || uuid.Validate(key) != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "L’attribution du badge est invalide.")
		return
	}
	if !decodeJSON(writer, request, 2<<10, &input) {
		return
	}
	if uuid.Validate(input.BadgeID) != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le badge sélectionné est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Award(request.Context(), AwardCommand{ActorID: principal.ID, AccountID: accountID, BadgeID: input.BadgeID, IdempotencyKey: key})
	if handler.mutationError(writer, request, "award account badge", err) {
		return
	}
	writeJSON(writer, http.StatusCreated, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) revokeAward(writer http.ResponseWriter, request *http.Request) {
	accountID, awardID, key := strings.TrimSpace(request.PathValue("accountID")), strings.TrimSpace(request.PathValue("awardID")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if uuid.Validate(accountID) != nil || uuid.Validate(awardID) != nil || uuid.Validate(key) != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le retrait du badge est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.RevokeAward(request.Context(), RevokeAwardCommand{ActorID: principal.ID, AccountID: accountID, AwardID: awardID, IdempotencyKey: key})
	if handler.mutationError(writer, request, "revoke account badge", err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func decodeBadgeInput(writer http.ResponseWriter, request *http.Request, creating bool) (badgeInput, string, bool) {
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	var input badgeInput
	if uuid.Validate(key) != nil || !decodeJSON(writer, request, 32<<10, &input) {
		if uuid.Validate(key) != nil {
			writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "La clé d’idempotence du badge est invalide.")
		}
		return input, key, false
	}
	input.Type = strings.ToLower(strings.TrimSpace(input.Type))
	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)
	input.ImagePath = strings.TrimSpace(input.ImagePath)
	input.Locale = normalizeLocale(input.Locale)
	if (!creating && input.Version < 1) || (creating && !validType(input.Type, false)) || utf8.RuneCountInString(input.Title) < 2 || utf8.RuneCountInString(input.Title) > 160 || utf8.RuneCountInString(input.Description) < 3 || utf8.RuneCountInString(input.Description) > 4000 || !validImagePath(input.ImagePath) || !localePattern.MatchString(input.Locale) || input.ConditionFrom < 0 || input.ConditionTo < input.ConditionFrom || (input.RewardScore != nil && (*input.RewardScore < 0 || *input.RewardScore > 1_000_000)) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les informations du badge sont invalides.")
		return input, key, false
	}
	return input, key, true
}

func validImagePath(value string) bool {
	if value == "" || len(value) > 1024 || strings.ContainsAny(value, "\r\n\x00\"'\\()") {
		return false
	}
	if strings.HasPrefix(value, "/") {
		return !strings.HasPrefix(value, "//")
	}
	parsed, err := url.Parse(value)
	return err == nil && (parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Host != "" && parsed.User == nil
}

func validType(value string, allowEmpty bool) bool {
	if value == "" {
		return allowEmpty
	}
	for _, candidate := range Types {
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
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le document JSON du badge est invalide.")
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
		writeError(writer, http.StatusNotFound, "not_found", "Badge introuvable.")
	case errors.Is(err, ErrVersionConflict):
		writeError(writer, http.StatusConflict, "version_conflict", "Le badge a changé. Rechargez-le avant de réessayer.")
	case errors.Is(err, ErrIdempotencyConflict):
		writeError(writer, http.StatusConflict, "idempotency_conflict", "Cette clé d’idempotence est déjà utilisée pour une autre action.")
	case errors.Is(err, ErrDuplicateThreshold):
		writeError(writer, http.StatusConflict, "duplicate_threshold", "Un badge de ce type utilise déjà ce seuil.")
	case errors.Is(err, ErrBadgeInUse):
		writeError(writer, http.StatusConflict, "badge_in_use", "Ce badge a déjà été attribué et ne peut plus être supprimé.")
	case errors.Is(err, ErrAccountNotFound):
		writeError(writer, http.StatusNotFound, "account_not_found", "Compte introuvable.")
	case errors.Is(err, ErrAwardNotFound):
		writeError(writer, http.StatusNotFound, "award_not_found", "Attribution introuvable.")
	case errors.Is(err, ErrAlreadyAwarded):
		writeError(writer, http.StatusConflict, "already_awarded", "Ce badge est déjà attribué à ce compte.")
	default:
		handler.internalError(writer, request, operation, err)
	}
	return true
}

func (handler *Handler) internalError(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "request_id", request.Header.Get("X-Request-ID"))
	writeError(writer, http.StatusInternalServerError, "internal_error", "L’administration des badges est temporairement indisponible.")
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
