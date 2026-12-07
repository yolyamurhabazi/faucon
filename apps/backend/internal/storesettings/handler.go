package storesettings

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"lms.local/platform/internal/identity"
)

type Handler struct {
	repository Repository
	auth       *identity.Middleware
	logger     *slog.Logger
}

func NewHandler(repository Repository, auth *identity.Middleware, logger *slog.Logger) *Handler {
	return &Handler{repository: repository, auth: auth, logger: logger}
}

// RegisterRoutes garde les deux permissions de la source : les réglages et la
// mise en avant sont deux droits distincts.
func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	read := func(permission string, next http.HandlerFunc) http.Handler {
		return handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission(permission, next)))
	}
	write := func(permission string, next http.HandlerFunc) http.Handler {
		return handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission(permission, next)))
	}
	mux.Handle("GET /api/v3/admin/store-settings", read("admin_store_settings", handler.read))
	mux.Handle("PATCH /api/v3/admin/store-settings", write("admin_store_settings", handler.update))
	mux.Handle("GET /api/v3/admin/store-settings/featured-products", read("admin_store_featured_products", handler.featured))
	mux.Handle("PUT /api/v3/admin/store-settings/featured-products", write("admin_store_featured_products", handler.setFeatured))
}

func (handler *Handler) read(writer http.ResponseWriter, request *http.Request) {
	workspace, err := handler.repository.Read(request.Context())
	if err != nil {
		handler.internal(writer, request, "read store settings", err)
		return
	}
	writeSettingsJSON(writer, http.StatusOK, map[string]any{"success": true, "data": workspace, "meta": map[string]string{"api_version": "v3"}})
}

func (handler *Handler) featured(writer http.ResponseWriter, request *http.Request) {
	search := strings.TrimSpace(request.URL.Query().Get("search"))
	if utf8.RuneCountInString(search) > 160 {
		settingsError(writer, http.StatusUnprocessableEntity, "validation_failed", "La recherche de produit est invalide.")
		return
	}
	workspace, err := handler.repository.Featured(request.Context(), search)
	if err != nil {
		handler.internal(writer, request, "read featured products", err)
		return
	}
	writeSettingsJSON(writer, http.StatusOK, map[string]any{"success": true, "data": workspace, "meta": map[string]string{"api_version": "v3"}})
}

type settingsInput struct {
	Version                       int64  `json:"version"`
	StorefrontEnabled             bool   `json:"storefront_enabled"`
	VirtualCommissionBasisPoints  int    `json:"virtual_commission_basis_points"`
	PhysicalCommissionBasisPoints int    `json:"physical_commission_basis_points"`
	TaxBasisPoints                int    `json:"tax_basis_points"`
	AllowVirtualProducts          bool   `json:"allow_virtual_products"`
	AllowPhysicalProducts         bool   `json:"allow_physical_products"`
	ShippingTrackingURL           string `json:"shipping_tracking_url"`
	ShowAddressInCart             bool   `json:"show_address_in_cart"`
	AddressIsOptional             bool   `json:"address_is_optional"`
	ReviewsEnabled                bool   `json:"reviews_enabled"`
}

func (handler *Handler) update(writer http.ResponseWriter, request *http.Request) {
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	var input settingsInput
	if !decodeSettingsJSON(writer, request, 8*1024, &input) {
		return
	}
	input.ShippingTrackingURL = strings.TrimSpace(input.ShippingTrackingURL)
	if input.Version < 1 || utf8.RuneCountInString(input.ShippingTrackingURL) > 2048 {
		settingsError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les réglages de la boutique sont invalides.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Update(request.Context(), UpdateCommand{ActorID: principal.ID, IdempotencyKey: key,
		ExpectedVersion: input.Version, Input: Input{
			StorefrontEnabled:             input.StorefrontEnabled,
			VirtualCommissionBasisPoints:  input.VirtualCommissionBasisPoints,
			PhysicalCommissionBasisPoints: input.PhysicalCommissionBasisPoints,
			TaxBasisPoints:                input.TaxBasisPoints,
			AllowVirtualProducts:          input.AllowVirtualProducts,
			AllowPhysicalProducts:         input.AllowPhysicalProducts,
			ShippingTrackingURL:           input.ShippingTrackingURL,
			ShowAddressInCart:             input.ShowAddressInCart,
			AddressIsOptional:             input.AddressIsOptional,
			ReviewsEnabled:                input.ReviewsEnabled,
		}})
	if handler.mutationError(writer, request, "update store settings", err) {
		return
	}
	writeSettingsJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}

// setFeatured remplace la sélection entière : un PUT, car c'est bien l'état
// complet qui est posé, et non un ajout.
func (handler *Handler) setFeatured(writer http.ResponseWriter, request *http.Request) {
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	var input struct {
		ProductIDs []string `json:"product_ids"`
	}
	if !decodeSettingsJSON(writer, request, 16*1024, &input) {
		return
	}
	if len(input.ProductIDs) > 50 {
		settingsError(writer, http.StatusUnprocessableEntity, "validation_failed", "Cinquante produits mis en avant au maximum.")
		return
	}
	cleaned := make([]string, 0, len(input.ProductIDs))
	seen := map[string]bool{}
	for _, id := range input.ProductIDs {
		id = strings.TrimSpace(id)
		if uuid.Validate(id) != nil || seen[id] {
			settingsError(writer, http.StatusUnprocessableEntity, "validation_failed", "La sélection contient un produit invalide ou répété.")
			return
		}
		seen[id] = true
		cleaned = append(cleaned, id)
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.SetFeatured(request.Context(), FeatureCommand{ActorID: principal.ID, IdempotencyKey: key, ProductIDs: cleaned})
	if handler.mutationError(writer, request, "set featured products", err) {
		return
	}
	writeSettingsJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}

func idempotencyKey(writer http.ResponseWriter, request *http.Request) (string, bool) {
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if uuid.Validate(key) != nil {
		settingsError(writer, http.StatusUnprocessableEntity, "validation_failed", "La clé d’idempotence est invalide.")
		return "", false
	}
	return key, true
}

func decodeSettingsJSON(writer http.ResponseWriter, request *http.Request, maximum int64, destination any) bool {
	request.Body = http.MaxBytesReader(writer, request.Body, maximum)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		settingsError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le document JSON est invalide.")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		settingsError(writer, http.StatusUnprocessableEntity, "validation_failed", "Un seul document JSON est accepté.")
		return false
	}
	return true
}

func (handler *Handler) mutationError(writer http.ResponseWriter, request *http.Request, operation string, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrVersionConflict):
		settingsError(writer, http.StatusConflict, "version_conflict", "Les réglages ont changé. Rechargez-les.")
	case errors.Is(err, ErrIdempotencyConflict):
		settingsError(writer, http.StatusConflict, "idempotency_conflict", "Cette clé est déjà utilisée pour une autre action.")
	case errors.Is(err, ErrInvalidProduct):
		settingsError(writer, http.StatusUnprocessableEntity, "invalid_product", "Seul un produit publié peut être mis en avant.")
	case errors.Is(err, ErrInvalidInput):
		settingsError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les réglages de la boutique sont invalides : vérifiez les taux, l’URL de suivi et les types de produits autorisés.")
	default:
		handler.internal(writer, request, operation, err)
	}
	return true
}

func (handler *Handler) internal(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "request_id", request.Header.Get("X-Request-ID"))
	settingsError(writer, http.StatusInternalServerError, "internal_error", "Les réglages de la boutique sont temporairement indisponibles.")
}

func settingsError(writer http.ResponseWriter, status int, code, message string) {
	writeSettingsJSON(writer, status, map[string]any{"success": false, "error": map[string]string{"code": code, "message": message}, "meta": map[string]string{"api_version": "v3"}})
}

func writeSettingsJSON(writer http.ResponseWriter, status int, payload any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
