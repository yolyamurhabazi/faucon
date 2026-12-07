package storereviews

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
	datePattern       = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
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
	mux.Handle("GET /api/v3/admin/store-reviews", read("admin_store_products_reviews", handler.list))
	mux.Handle("GET /api/v3/admin/store-reviews/{identifier}", read("admin_store_products_reviews_detail_show", handler.show))
	mux.Handle("PATCH /api/v3/admin/store-reviews/{identifier}/status", write("admin_store_products_reviews_status_toggle", handler.moderate))
	mux.Handle("DELETE /api/v3/admin/store-reviews/{identifier}", write("admin_store_products_reviews_delete", handler.delete))
}

func (handler *Handler) list(writer http.ResponseWriter, request *http.Request) {
	input := request.URL.Query()
	page, _ := strconv.Atoi(input.Get("page"))
	perPage, _ := strconv.Atoi(input.Get("per_page"))
	search := strings.TrimSpace(input.Get("search"))
	status := strings.TrimSpace(input.Get("status"))
	product := strings.TrimSpace(input.Get("product"))
	from := strings.TrimSpace(input.Get("from"))
	to := strings.TrimSpace(input.Get("to"))
	validStatus := status == "" || status == StatusPending || status == StatusActive
	validProduct := product == "" || identifierPattern.MatchString(product)
	validDates := (from == "" || datePattern.MatchString(from)) && (to == "" || datePattern.MatchString(to))
	if utf8.RuneCountInString(search) > 160 || page < 0 || perPage < 0 || perPage > 100 || !validStatus || !validProduct || !validDates {
		reviewError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les filtres des avis sont invalides.")
		return
	}
	result, err := handler.repository.List(request.Context(), Query{Search: search, Status: status, ProductID: product, From: from, To: to, Page: page, PerPage: perPage})
	if err != nil {
		handler.internal(writer, request, "list store reviews", err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result.Items, "meta": map[string]any{"api_version": "v3", "pagination": result.Page, "summary": result.Summary}})
}

func (handler *Handler) show(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if !identifierPattern.MatchString(identifier) {
		reviewError(writer, http.StatusNotFound, "not_found", "Avis introuvable.")
		return
	}
	item, err := handler.repository.Find(request.Context(), identifier)
	if errors.Is(err, ErrNotFound) {
		reviewError(writer, http.StatusNotFound, "not_found", "Avis introuvable.")
		return
	}
	if err != nil {
		handler.internal(writer, request, "show store review", err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"success": true, "data": item, "meta": map[string]string{"api_version": "v3"}})
}

func (handler *Handler) moderate(writer http.ResponseWriter, request *http.Request) {
	identifier, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !identifierPattern.MatchString(identifier) || uuid.Validate(key) != nil {
		reviewError(writer, http.StatusUnprocessableEntity, "validation_failed", "La modération est invalide.")
		return
	}
	var input struct {
		Version int64  `json:"version"`
		Status  string `json:"status"`
	}
	if !decodeJSON(writer, request, 2048, &input) {
		return
	}
	input.Status = strings.ToLower(strings.TrimSpace(input.Status))
	if input.Version < 1 || (input.Status != StatusPending && input.Status != StatusActive) {
		reviewError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le statut demandé est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Moderate(request.Context(), ModerateCommand{ActorID: principal.ID, ReviewID: identifier, IdempotencyKey: key, ExpectedVersion: input.Version, Status: input.Status})
	if handler.mutationError(writer, request, "moderate store review", err) {
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}

func (handler *Handler) delete(writer http.ResponseWriter, request *http.Request) {
	identifier, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !identifierPattern.MatchString(identifier) || uuid.Validate(key) != nil {
		reviewError(writer, http.StatusUnprocessableEntity, "validation_failed", "La suppression est invalide.")
		return
	}
	var input struct {
		Version int64 `json:"version"`
	}
	if !decodeJSON(writer, request, 2048, &input) {
		return
	}
	if input.Version < 1 {
		reviewError(writer, http.StatusUnprocessableEntity, "validation_failed", "La suppression est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Delete(request.Context(), DeleteCommand{ActorID: principal.ID, ReviewID: identifier, IdempotencyKey: key, ExpectedVersion: input.Version})
	if handler.mutationError(writer, request, "delete store review", err) {
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}

func decodeJSON(writer http.ResponseWriter, request *http.Request, maximum int64, destination any) bool {
	request.Body = http.MaxBytesReader(writer, request.Body, maximum)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		reviewError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le document JSON est invalide.")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		reviewError(writer, http.StatusUnprocessableEntity, "validation_failed", "Un seul document JSON est accepté.")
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
		reviewError(writer, http.StatusNotFound, "not_found", "Avis introuvable.")
	case errors.Is(err, ErrVersionConflict):
		reviewError(writer, http.StatusConflict, "version_conflict", "L’avis a changé. Rechargez-le.")
	case errors.Is(err, ErrIdempotencyConflict):
		reviewError(writer, http.StatusConflict, "idempotency_conflict", "Cette clé est déjà utilisée pour une autre action.")
	case errors.Is(err, ErrInvalidStatus):
		reviewError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le statut demandé est invalide.")
	default:
		handler.internal(writer, request, operation, err)
	}
	return true
}

func (handler *Handler) internal(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "request_id", request.Header.Get("X-Request-ID"))
	reviewError(writer, http.StatusInternalServerError, "internal_error", "L’administration des avis est temporairement indisponible.")
}

func reviewError(writer http.ResponseWriter, status int, code, message string) {
	writeJSON(writer, status, map[string]any{"success": false, "error": map[string]string{"code": code, "message": message}, "meta": map[string]string{"api_version": "v3"}})
}

func writeJSON(writer http.ResponseWriter, status int, payload any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
