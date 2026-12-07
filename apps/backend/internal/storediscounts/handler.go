package storediscounts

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

var (
	discountIdentifierPattern = regexp.MustCompile(`^(?:-?[1-9][0-9]{0,18}|[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})$`)
	discountSortValues        = map[string]bool{"": true, "percent_asc": true, "percent_desc": true, "created_at_asc": true, "created_at_desc": true, "expire_at_asc": true, "expire_at_desc": true}
	discountStatusValues      = map[string]bool{"": true, "active": true, "inactive": true}
)

type Handler struct {
	repository Repository
	auth       *identity.Middleware
	logger     *slog.Logger
}

func NewHandler(repository Repository, auth *identity.Middleware, logger *slog.Logger) *Handler {
	return &Handler{repository: repository, auth: auth, logger: logger}
}

// RegisterRoutes rétablit la permission attendue sur chaque action. Laravel
// autorisait la mise à jour avec `admin_store_discounts_create` et gardait le
// formulaire d'édition derrière `admin_product_discount_edit`, une permission
// d'un autre domaine, alors que `admin_store_discounts_edit` existe.
func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	read := func(permission string, next http.HandlerFunc) http.Handler {
		return handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission(permission, next)))
	}
	write := func(permission string, next http.HandlerFunc) http.Handler {
		return handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission(permission, next)))
	}
	mux.Handle("GET /api/v3/admin/store-discounts", read("admin_store_discounts", handler.list))
	mux.Handle("GET /api/v3/admin/store-discounts/product-options", read("admin_store_discounts_create", handler.productOptions))
	mux.Handle("GET /api/v3/admin/store-discounts/{identifier}", read("admin_store_discounts_edit", handler.show))
	mux.Handle("POST /api/v3/admin/store-discounts", write("admin_store_discounts_create", handler.create))
	mux.Handle("PATCH /api/v3/admin/store-discounts/{identifier}", write("admin_store_discounts_edit", handler.update))
	mux.Handle("DELETE /api/v3/admin/store-discounts/{identifier}", write("admin_store_discounts_delete", handler.delete))
}

func (handler *Handler) list(writer http.ResponseWriter, request *http.Request) {
	input := request.URL.Query()
	page, _ := strconv.Atoi(input.Get("page"))
	perPage, _ := strconv.Atoi(input.Get("per_page"))
	search := strings.TrimSpace(input.Get("search"))
	status := strings.TrimSpace(input.Get("status"))
	product := strings.TrimSpace(input.Get("product"))
	sort := strings.TrimSpace(input.Get("sort"))
	from, fromOK := optionalDate(input.Get("from"))
	to, toOK := optionalDate(input.Get("to"))
	if utf8.RuneCountInString(search) > 160 || page < 0 || perPage < 0 || perPage > 100 ||
		!discountStatusValues[status] || !discountSortValues[sort] || !fromOK || !toOK ||
		(product != "" && !discountIdentifierPattern.MatchString(product)) {
		discountError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les filtres des remises sont invalides.")
		return
	}
	result, err := handler.repository.List(request.Context(), Query{Search: search, Status: status, Product: product, Sort: sort, From: from, To: to, Page: page, PerPage: perPage})
	if err != nil {
		handler.internal(writer, request, "list store discounts", err)
		return
	}
	writeDiscountJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result.Items, "meta": map[string]any{"api_version": "v3", "pagination": result.Page, "summary": result.Summary}})
}

func (handler *Handler) productOptions(writer http.ResponseWriter, request *http.Request) {
	search := strings.TrimSpace(request.URL.Query().Get("search"))
	if utf8.RuneCountInString(search) > 160 {
		discountError(writer, http.StatusUnprocessableEntity, "validation_failed", "La recherche de produit est invalide.")
		return
	}
	items, err := handler.repository.ProductOptions(request.Context(), search)
	if err != nil {
		handler.internal(writer, request, "list store discount products", err)
		return
	}
	writeDiscountJSON(writer, http.StatusOK, map[string]any{"success": true, "data": items, "meta": map[string]any{"api_version": "v3", "count": len(items)}})
}

func (handler *Handler) show(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if !discountIdentifierPattern.MatchString(identifier) {
		discountError(writer, http.StatusNotFound, "not_found", "Remise introuvable.")
		return
	}
	item, err := handler.repository.Find(request.Context(), identifier)
	if errors.Is(err, ErrNotFound) {
		discountError(writer, http.StatusNotFound, "not_found", "Remise introuvable.")
		return
	}
	if err != nil {
		handler.internal(writer, request, "show store discount", err)
		return
	}
	writeDiscountJSON(writer, http.StatusOK, map[string]any{"success": true, "data": item, "meta": map[string]string{"api_version": "v3"}})
}

type discountInput struct {
	Version   int64  `json:"version"`
	ProductID string `json:"product_id"`
	Name      string `json:"name"`
	Percent   int    `json:"percent"`
	UsageCap  *int   `json:"usage_cap"`
	Status    string `json:"status"`
	StartsAt  string `json:"starts_at"`
	EndsAt    string `json:"ends_at"`
}

func (handler *Handler) create(writer http.ResponseWriter, request *http.Request) {
	input, key, ok := decodeDiscountInput(writer, request, false)
	if !ok {
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Create(request.Context(), CreateCommand{ActorID: principal.ID, IdempotencyKey: key, Input: input.toDomain()})
	if handler.mutationError(writer, request, "create store discount", err) {
		return
	}
	writeDiscountJSON(writer, http.StatusCreated, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}

func (handler *Handler) update(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	input, key, ok := decodeDiscountInput(writer, request, true)
	if !ok {
		return
	}
	if !discountIdentifierPattern.MatchString(identifier) {
		discountError(writer, http.StatusUnprocessableEntity, "validation_failed", "La remise est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Update(request.Context(), UpdateCommand{ActorID: principal.ID, DiscountID: identifier, IdempotencyKey: key, ExpectedVersion: input.Version, Input: input.toDomain()})
	if handler.mutationError(writer, request, "update store discount", err) {
		return
	}
	writeDiscountJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}

func (handler *Handler) delete(writer http.ResponseWriter, request *http.Request) {
	identifier, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !discountIdentifierPattern.MatchString(identifier) || uuid.Validate(key) != nil {
		discountError(writer, http.StatusUnprocessableEntity, "validation_failed", "La suppression est invalide.")
		return
	}
	var input struct {
		Version int64 `json:"version"`
	}
	if !decodeDiscountJSON(writer, request, 2048, &input) {
		return
	}
	if input.Version < 1 {
		discountError(writer, http.StatusUnprocessableEntity, "validation_failed", "La suppression est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Delete(request.Context(), DeleteCommand{ActorID: principal.ID, DiscountID: identifier, IdempotencyKey: key, ExpectedVersion: input.Version})
	if handler.mutationError(writer, request, "delete store discount", err) {
		return
	}
	writeDiscountJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}

func decodeDiscountInput(writer http.ResponseWriter, request *http.Request, updating bool) (discountInput, string, bool) {
	var input discountInput
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if uuid.Validate(key) != nil {
		discountError(writer, http.StatusUnprocessableEntity, "validation_failed", "La clé d’idempotence est invalide.")
		return input, key, false
	}
	if !decodeDiscountJSON(writer, request, 8*1024, &input) {
		return input, key, false
	}
	input.ProductID = strings.TrimSpace(input.ProductID)
	input.Name = strings.TrimSpace(input.Name)
	input.Status = strings.TrimSpace(input.Status)
	starts, startsOK := instant(input.StartsAt)
	ends, endsOK := instant(input.EndsAt)
	if (updating && input.Version < 1) || uuid.Validate(input.ProductID) != nil ||
		utf8.RuneCountInString(input.Name) > 255 ||
		input.Percent < 1 || input.Percent > 100 ||
		(input.UsageCap != nil && (*input.UsageCap < 1 || *input.UsageCap > 1_000_000)) ||
		(input.Status != "active" && input.Status != "inactive") ||
		!startsOK || !endsOK || !ends.After(starts) {
		discountError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les informations de la remise sont invalides.")
		return input, key, false
	}
	input.StartsAt, input.EndsAt = starts.Format(time.RFC3339), ends.Format(time.RFC3339)
	return input, key, true
}

func (input discountInput) toDomain() Input {
	starts, _ := instant(input.StartsAt)
	ends, _ := instant(input.EndsAt)
	return Input{ProductID: input.ProductID, Name: input.Name, Percent: input.Percent, UsageCap: input.UsageCap, Status: input.Status, StartsAt: starts, EndsAt: ends}
}

// instant n'accepte qu'un instant explicitement fuseauté. Laravel recevait une
// date locale et la convertissait avec le fuseau de la plateforme, de sorte
// qu'une même remise commençait à une heure différente selon qui la créait.
func instant(value string) (time.Time, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, false
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, false
	}
	return parsed.UTC(), true
}

func optionalDate(value string) (*time.Time, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, true
	}
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return nil, false
	}
	return &parsed, true
}

func decodeDiscountJSON(writer http.ResponseWriter, request *http.Request, maximum int64, destination any) bool {
	request.Body = http.MaxBytesReader(writer, request.Body, maximum)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		discountError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le document JSON est invalide.")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		discountError(writer, http.StatusUnprocessableEntity, "validation_failed", "Un seul document JSON est accepté.")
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
		discountError(writer, http.StatusNotFound, "not_found", "Remise introuvable.")
	case errors.Is(err, ErrVersionConflict):
		discountError(writer, http.StatusConflict, "version_conflict", "La remise a changé. Rechargez-la.")
	case errors.Is(err, ErrIdempotencyConflict):
		discountError(writer, http.StatusConflict, "idempotency_conflict", "Cette clé est déjà utilisée pour une autre action.")
	case errors.Is(err, ErrInvalidProduct):
		discountError(writer, http.StatusUnprocessableEntity, "invalid_product", "Le produit sélectionné est invalide.")
	case errors.Is(err, ErrInvalidWindow):
		discountError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les informations de la remise sont invalides.")
	case errors.Is(err, ErrActiveOverlap):
		discountError(writer, http.StatusConflict, "active_discount_overlap", "Ce produit porte déjà une remise active sur cette période.")
	case errors.Is(err, ErrDiscountConsumed):
		discountError(writer, http.StatusConflict, "discount_consumed", "Cette remise a déjà été appliquée à une vente et ne peut plus être supprimée.")
	default:
		handler.internal(writer, request, operation, err)
	}
	return true
}

func (handler *Handler) internal(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "request_id", request.Header.Get("X-Request-ID"))
	discountError(writer, http.StatusInternalServerError, "internal_error", "L’administration des remises est temporairement indisponible.")
}

func discountError(writer http.ResponseWriter, status int, code, message string) {
	writeDiscountJSON(writer, status, map[string]any{"success": false, "error": map[string]string{"code": code, "message": message}, "meta": map[string]string{"api_version": "v3"}})
}

func writeDiscountJSON(writer http.ResponseWriter, status int, payload any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
