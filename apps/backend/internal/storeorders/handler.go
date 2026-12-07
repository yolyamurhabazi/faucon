package storeorders

import (
	"encoding/csv"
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
	trackingCodePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._/-]{2,254}$`)
	saleStatusValues    = map[string]bool{"": true, "active": true, "refunded": true}
	deliveryValues      = map[string]bool{"": true, "available": true, "pending": true, "processing": true, "shipped": true, "delivered": true, "refunded": true, "cancelled": true}
	orderSortValues     = map[string]bool{"": true, "sold_at_asc": true, "sold_at_desc": true, "amount_asc": true, "amount_desc": true}
)

type Handler struct {
	repository Repository
	auth       *identity.Middleware
	logger     *slog.Logger
}

func NewHandler(repository Repository, auth *identity.Middleware, logger *slog.Logger) *Handler {
	return &Handler{repository: repository, auth: auth, logger: logger}
}

// RegisterRoutes garde les six permissions de la source, et fait du
// remboursement une écriture. Il était exposé en GET, donc déclenchable par
// un préchargement de lien.
func (handler *Handler) RegisterRoutes(mux *http.ServeMux) {
	read := func(permission string, next http.HandlerFunc) http.Handler {
		return handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission(permission, next)))
	}
	write := func(permission string, next http.HandlerFunc) http.Handler {
		return handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission(permission, next)))
	}
	mux.Handle("GET /api/v3/admin/store-orders", read("admin_store_products_orders", handler.list))
	mux.Handle("GET /api/v3/admin/store-orders/in-house", read("admin_store_in_house_orders", handler.inHouse))
	mux.Handle("GET /api/v3/admin/store-orders/export", read("admin_store_products_orders_export", handler.export))
	mux.Handle("GET /api/v3/admin/store-orders/{identifier}", read("admin_store_products_orders", handler.show))
	mux.Handle("GET /api/v3/admin/store-orders/{identifier}/invoice", read("admin_store_products_orders_invoice", handler.invoice))
	mux.Handle("PATCH /api/v3/admin/store-orders/{identifier}/tracking-code", write("admin_store_products_orders_tracking_code", handler.setTrackingCode))
	mux.Handle("POST /api/v3/admin/store-orders/{identifier}/refund", write("admin_store_products_orders_refund", handler.refund))
}

func (handler *Handler) list(writer http.ResponseWriter, request *http.Request) {
	handler.listing(writer, request, false)
}

// inHouse reproduit `/admin/store/in-house-orders`, qui avait sa propre
// permission : les commandes vendues par le personnel.
func (handler *Handler) inHouse(writer http.ResponseWriter, request *http.Request) {
	handler.listing(writer, request, true)
}

func (handler *Handler) listing(writer http.ResponseWriter, request *http.Request, forceInHouse bool) {
	query, ok := handler.readQuery(writer, request, forceInHouse)
	if !ok {
		return
	}
	result, err := handler.repository.List(request.Context(), query)
	if err != nil {
		handler.internal(writer, request, "list store orders", err)
		return
	}
	writeOrderJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result.Items,
		"meta": map[string]any{"api_version": "v3", "pagination": result.Page, "summary": result.Summary}})
}

func (handler *Handler) readQuery(writer http.ResponseWriter, request *http.Request, forceInHouse bool) (Query, bool) {
	input := request.URL.Query()
	page, _ := strconv.Atoi(input.Get("page"))
	perPage, _ := strconv.Atoi(input.Get("per_page"))
	search := strings.TrimSpace(input.Get("search"))
	status := strings.TrimSpace(input.Get("status"))
	delivery := strings.TrimSpace(input.Get("delivery"))
	seller := strings.TrimSpace(input.Get("seller"))
	sort := strings.TrimSpace(input.Get("sort"))
	from, fromOK := optionalDate(input.Get("from"))
	to, toOK := optionalDate(input.Get("to"))
	inHouse := forceInHouse || input.Get("in_house") == "1"
	if utf8.RuneCountInString(search) > 160 || page < 0 || perPage < 0 || perPage > 100 ||
		!saleStatusValues[status] || !deliveryValues[delivery] || !orderSortValues[sort] ||
		!fromOK || !toOK || (seller != "" && uuid.Validate(seller) != nil) {
		orderError(writer, http.StatusUnprocessableEntity, "validation_failed", "Les filtres des commandes sont invalides.")
		return Query{}, false
	}
	return Query{Search: search, Status: status, Delivery: delivery, Seller: seller, Sort: sort,
		From: from, To: to, InHouseOnly: inHouse, Page: page, PerPage: perPage}, true
}

func (handler *Handler) export(writer http.ResponseWriter, request *http.Request) {
	query, ok := handler.readQuery(writer, request, false)
	if !ok {
		return
	}
	items, err := handler.repository.Export(request.Context(), query)
	if errors.Is(err, ErrInvalidInput) {
		orderError(writer, http.StatusRequestEntityTooLarge, "export_too_large", "L’export dépasse 100 000 lignes. Ajoutez des filtres.")
		return
	}
	if err != nil {
		handler.internal(writer, request, "export store orders", err)
		return
	}
	writer.Header().Set("Content-Type", "text/csv; charset=utf-8")
	writer.Header().Set("Content-Disposition", `attachment; filename="store-orders-`+time.Now().UTC().Format("20060102-150405")+`.csv"`)
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = writer.Write([]byte{0xef, 0xbb, 0xbf})
	csvWriter := csv.NewWriter(writer)
	_ = csvWriter.Write([]string{"sale_id", "order_reference", "product", "product_type", "seller", "buyer", "currency",
		"quantity", "total_minor", "tax_minor", "commission_minor", "seller_net_minor", "sale_status", "delivery_status", "sold_at"})
	for _, item := range items {
		_ = csvWriter.Write([]string{safeOrderCSVCell(item.SaleID), safeOrderCSVCell(item.OrderReference),
			safeOrderCSVCell(item.ProductTitle), safeOrderCSVCell(item.ProductType),
			safeOrderCSVCell(item.SellerName), safeOrderCSVCell(item.BuyerName), safeOrderCSVCell(item.Currency),
			strconv.Itoa(item.Quantity), strconv.FormatInt(item.TotalMinor, 10), strconv.FormatInt(item.TaxMinor, 10),
			strconv.FormatInt(item.CommissionMinor, 10), strconv.FormatInt(item.SellerNetMinor, 10),
			safeOrderCSVCell(item.SaleStatus), safeOrderCSVCell(item.FulfillmentStatus),
			item.SoldAt.UTC().Format(time.RFC3339)})
	}
	csvWriter.Flush()
	if err := csvWriter.Error(); err != nil {
		handler.logger.Error("write store order export", "error", err, "request_id", request.Header.Get("X-Request-ID"))
	}
}

// safeOrderCSVCell neutralise l'injection de formule : un nom commençant par
// `=` ne doit pas s'exécuter dans un tableur.
func safeOrderCSVCell(value string) string {
	value = strings.ReplaceAll(value, "\x00", "")
	value = strings.ReplaceAll(value, "\r", " ")
	value = strings.ReplaceAll(value, "\n", " ")
	trimmed := strings.TrimLeft(value, " \t")
	if trimmed != "" && strings.ContainsRune("=+-@", rune(trimmed[0])) {
		return "'" + value
	}
	return value
}

func (handler *Handler) show(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if uuid.Validate(identifier) != nil {
		orderError(writer, http.StatusNotFound, "not_found", "Commande introuvable.")
		return
	}
	item, err := handler.repository.Find(request.Context(), identifier)
	if errors.Is(err, ErrNotFound) {
		orderError(writer, http.StatusNotFound, "not_found", "Commande introuvable.")
		return
	}
	if err != nil {
		handler.internal(writer, request, "show store order", err)
		return
	}
	writeOrderJSON(writer, http.StatusOK, map[string]any{"success": true, "data": item, "meta": map[string]string{"api_version": "v3"}})
}

func (handler *Handler) invoice(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if uuid.Validate(identifier) != nil {
		orderError(writer, http.StatusNotFound, "not_found", "Commande introuvable.")
		return
	}
	invoice, err := handler.repository.Invoice(request.Context(), identifier)
	if errors.Is(err, ErrNotFound) {
		orderError(writer, http.StatusNotFound, "not_found", "Commande introuvable.")
		return
	}
	if err != nil {
		handler.internal(writer, request, "show store order invoice", err)
		return
	}
	writeOrderJSON(writer, http.StatusOK, map[string]any{"success": true, "data": invoice, "meta": map[string]string{"api_version": "v3"}})
}

func (handler *Handler) setTrackingCode(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	var input struct {
		TrackingCode string `json:"tracking_code"`
	}
	if !decodeOrderJSON(writer, request, 4096, &input) {
		return
	}
	input.TrackingCode = strings.TrimSpace(input.TrackingCode)
	if uuid.Validate(identifier) != nil || !trackingCodePattern.MatchString(input.TrackingCode) {
		orderError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le code de suivi est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.SetTrackingCode(request.Context(), TrackingCommand{ActorID: principal.ID,
		SaleID: identifier, IdempotencyKey: key, TrackingCode: input.TrackingCode})
	if handler.mutationError(writer, request, "set store order tracking code", err) {
		return
	}
	writeOrderJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
}

// refund est une écriture explicite : la source l'exposait en GET.
func (handler *Handler) refund(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	key, ok := idempotencyKey(writer, request)
	if !ok {
		return
	}
	var input struct {
		Reason  string `json:"reason"`
		Restock bool   `json:"restock"`
	}
	if !decodeOrderJSON(writer, request, 4096, &input) {
		return
	}
	input.Reason = strings.TrimSpace(input.Reason)
	// La base exige une raison de 3 à 1000 caractères quand elle est donnée.
	reasonLength := utf8.RuneCountInString(input.Reason)
	if uuid.Validate(identifier) != nil || (reasonLength > 0 && (reasonLength < 3 || reasonLength > 1000)) {
		orderError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le remboursement est invalide.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.Refund(request.Context(), RefundCommand{ActorID: principal.ID,
		SaleID: identifier, IdempotencyKey: key, Reason: input.Reason, Restock: input.Restock})
	if handler.mutationError(writer, request, "refund store order line", err) {
		return
	}
	writeOrderJSON(writer, http.StatusOK, map[string]any{"success": true, "data": result, "meta": map[string]string{"api_version": "v3"}})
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

func idempotencyKey(writer http.ResponseWriter, request *http.Request) (string, bool) {
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if uuid.Validate(key) != nil {
		orderError(writer, http.StatusUnprocessableEntity, "validation_failed", "La clé d’idempotence est invalide.")
		return "", false
	}
	return key, true
}

func decodeOrderJSON(writer http.ResponseWriter, request *http.Request, maximum int64, destination any) bool {
	request.Body = http.MaxBytesReader(writer, request.Body, maximum)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		orderError(writer, http.StatusUnprocessableEntity, "validation_failed", "Le document JSON est invalide.")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		orderError(writer, http.StatusUnprocessableEntity, "validation_failed", "Un seul document JSON est accepté.")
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
		orderError(writer, http.StatusNotFound, "not_found", "Commande introuvable.")
	case errors.Is(err, ErrIdempotencyConflict):
		orderError(writer, http.StatusConflict, "idempotency_conflict", "Cette clé est déjà utilisée pour une autre action.")
	case errors.Is(err, ErrAlreadyRefunded):
		orderError(writer, http.StatusConflict, "already_refunded", "Cette ligne a déjà été remboursée.")
	case errors.Is(err, ErrRefundExceedsOrder):
		orderError(writer, http.StatusConflict, "refund_exceeds_order", "Le remboursement dépasserait le total de la commande.")
	case errors.Is(err, ErrRefundState):
		orderError(writer, http.StatusConflict, "refund_state", "Cette ligne ne peut pas être traitée dans son état actuel.")
	case errors.Is(err, ErrNotShippable):
		orderError(writer, http.StatusUnprocessableEntity, "not_shippable", "Seule une livraison physique porte un code de suivi.")
	case errors.Is(err, ErrInvalidInput):
		orderError(writer, http.StatusUnprocessableEntity, "validation_failed", "La demande est invalide.")
	default:
		handler.internal(writer, request, operation, err)
	}
	return true
}

func (handler *Handler) internal(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "request_id", request.Header.Get("X-Request-ID"))
	orderError(writer, http.StatusInternalServerError, "internal_error", "L’administration des commandes est temporairement indisponible.")
}

func orderError(writer http.ResponseWriter, status int, code, message string) {
	writeOrderJSON(writer, status, map[string]any{"success": false, "error": map[string]string{"code": code, "message": message}, "meta": map[string]string{"api_version": "v3"}})
}

func writeOrderJSON(writer http.ResponseWriter, status int, payload any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
