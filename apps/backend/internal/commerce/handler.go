package commerce

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"lms.local/platform/internal/identity"
)

var (
	identifierPattern      = regexp.MustCompile(`^[A-Za-z0-9-]{1,128}$`)
	uuidPattern            = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	currencyPattern        = regexp.MustCompile(`^[A-Z]{3}$`)
	orderReferencePattern  = regexp.MustCompile(`^FT-[A-F0-9]{12}$`)
	couponCodePattern      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{2,63}$`)
	paymentProviderPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
	payoutReferencePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{3,190}$`)
	countryPattern         = regexp.MustCompile(`^[A-Z]{2}$`)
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
	mux.Handle("GET /api/v3/me/cart", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.show))))
	mux.Handle("POST /api/v3/cart/courses/{identifier}", handler.auth.RequireMutation(identity.RequireVerified(http.HandlerFunc(handler.addCourse))))
	mux.Handle("POST /api/v3/cart/bundles/{identifier}", handler.auth.RequireMutation(identity.RequireVerified(http.HandlerFunc(handler.addBundle))))
	mux.Handle("POST /api/v3/cart/products/{identifier}", handler.auth.RequireMutation(identity.RequireVerified(http.HandlerFunc(handler.addProduct))))
	mux.Handle("POST /api/v3/cart/event-tickets/{identifier}", handler.auth.RequireMutation(identity.RequireVerified(http.HandlerFunc(handler.addEventTicket))))
	mux.Handle("POST /api/v3/cart/meeting-packages/{identifier}", handler.auth.RequireMutation(identity.RequireVerified(http.HandlerFunc(handler.addMeetingPackage))))
	mux.Handle("POST /api/v3/meeting-packages/{identifier}/acquire", handler.auth.RequireMutation(identity.RequireVerified(http.HandlerFunc(handler.acquireMeetingPackage))))
	mux.Handle("PATCH /api/v3/cart/items/{identifier}", handler.auth.RequireMutation(identity.RequireVerified(http.HandlerFunc(handler.updateItemQuantity))))
	mux.Handle("DELETE /api/v3/cart/items/{identifier}", handler.auth.RequireMutation(identity.RequireVerified(http.HandlerFunc(handler.removeItem))))
	mux.Handle("POST /api/v3/cart/coupons/validate", handler.auth.RequireMutation(identity.RequireVerified(http.HandlerFunc(handler.validateCoupon))))
	mux.Handle("POST /api/v3/checkout/orders", handler.auth.RequireMutation(identity.RequireVerified(http.HandlerFunc(handler.createOrder))))
	mux.Handle("GET /api/v3/me/orders/{identifier}", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.showOrder))))
	mux.Handle("GET /api/v3/me/purchases", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.purchases))))
	mux.Handle("GET /api/v3/me/event-tickets", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.eventPasses))))
	mux.Handle("GET /api/v3/me/event-tickets/{identifier}", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.eventPass))))
	mux.Handle("GET /api/v3/me/events/{identifier}/attendees", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.eventAttendees))))
	mux.Handle("POST /api/v3/me/events/{identifier}/check-ins", handler.auth.RequireMutation(identity.RequireVerified(http.HandlerFunc(handler.checkInEventTicket))))
	mux.Handle("GET /api/v3/me/product-fulfillments", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.productFulfillments))))
	mux.Handle("PATCH /api/v3/me/product-fulfillments/{identifier}", handler.auth.RequireMutation(identity.RequireVerified(http.HandlerFunc(handler.updateProductFulfillment))))
	mux.Handle("POST /api/v3/orders/{identifier}/offline-payment", handler.auth.RequireMutation(identity.RequireVerified(http.HandlerFunc(handler.submitOfflinePayment))))
	mux.Handle("GET /api/v3/admin/offline-payment-accounts", handler.auth.RequireSession(identity.RequireVerified(requireCommerceAdmin(identity.RequirePermission("admin_settings_financial", http.HandlerFunc(handler.offlinePaymentAccounts))))))
	mux.Handle("POST /api/v3/admin/offline-payment-accounts", handler.auth.RequireMutation(identity.RequireVerified(requireCommerceAdmin(identity.RequirePermission("admin_settings_financial", http.HandlerFunc(handler.createOfflinePaymentAccount))))))
	mux.Handle("GET /api/v3/admin/discount-codes", handler.auth.RequireSession(identity.RequireVerified(requireCommerceAdmin(identity.RequirePermission("admin_discount_codes_list", http.HandlerFunc(handler.discountCodes))))))
	mux.Handle("POST /api/v3/admin/discount-codes", handler.auth.RequireMutation(identity.RequireVerified(requireCommerceAdmin(identity.RequirePermission("admin_discount_codes_create", http.HandlerFunc(handler.createDiscountCode))))))
	mux.Handle("PATCH /api/v3/admin/discount-codes/{identifier}", handler.auth.RequireMutation(identity.RequireVerified(requireCommerceAdmin(identity.RequirePermission("admin_discount_codes_edit", http.HandlerFunc(handler.updateDiscountCode))))))
	mux.Handle("GET /api/v3/admin/offline-payments", handler.auth.RequireSession(identity.RequireVerified(requireCommerceAdmin(identity.RequirePermission("admin_offline_payments_list", http.HandlerFunc(handler.offlinePayments))))))
	mux.Handle("POST /api/v3/admin/offline-payments/{identifier}/approve", handler.auth.RequireMutation(identity.RequireVerified(requireCommerceAdmin(identity.RequirePermission("admin_offline_payments_approved", http.HandlerFunc(handler.approveOfflinePayment))))))
	mux.Handle("POST /api/v3/admin/offline-payments/{identifier}/reject", handler.auth.RequireMutation(identity.RequireVerified(requireCommerceAdmin(identity.RequirePermission("admin_offline_payments_reject", http.HandlerFunc(handler.rejectOfflinePayment))))))
	mux.Handle("POST /api/v3/admin/offline-payments/{identifier}/refund", handler.auth.RequireMutation(identity.RequireVerified(requireCommerceAdmin(identity.RequirePermission("admin_sales_refund", http.HandlerFunc(handler.refundOfflinePayment))))))
	mux.Handle("GET /api/v3/admin/financial/transactions", handler.auth.RequireSession(identity.RequireVerified(requireCommerceAdmin(identity.RequirePermission("admin_sales_list", http.HandlerFunc(handler.financialTransactions))))))
	mux.Handle("GET /api/v3/admin/payment-reconciliations", handler.auth.RequireSession(identity.RequireVerified(requireCommerceAdmin(identity.RequirePermission("admin_sales_list", http.HandlerFunc(handler.paymentReconciliations))))))
	mux.Handle("POST /api/v3/admin/payment-reconciliations", handler.auth.RequireMutation(identity.RequireVerified(requireCommerceAdmin(identity.RequirePermission("admin_sales_list", http.HandlerFunc(handler.createPaymentReconciliation))))))
	mux.Handle("GET /api/v3/admin/payment-reconciliations/{identifier}", handler.auth.RequireSession(identity.RequireVerified(requireCommerceAdmin(identity.RequirePermission("admin_sales_list", http.HandlerFunc(handler.paymentReconciliation))))))
	mux.Handle("GET /api/v3/me/payouts/summary", handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission("panel_financial_payout", http.HandlerFunc(handler.payoutSummary)))))
	mux.Handle("GET /api/v3/me/payouts", handler.auth.RequireSession(identity.RequireVerified(identity.RequirePermission("panel_financial_payout", http.HandlerFunc(handler.payouts)))))
	mux.Handle("POST /api/v3/me/payouts", handler.auth.RequireMutation(identity.RequireVerified(identity.RequirePermission("panel_financial_payout", http.HandlerFunc(handler.createPayout)))))
	mux.Handle("GET /api/v3/admin/payouts", handler.auth.RequireSession(identity.RequireVerified(requireCommerceAdmin(identity.RequirePermission("admin_payouts_list", http.HandlerFunc(handler.adminPayouts))))))
	mux.Handle("POST /api/v3/admin/payouts/{identifier}/complete", handler.auth.RequireMutation(identity.RequireVerified(requireCommerceAdmin(identity.RequirePermission("admin_payouts_payout", http.HandlerFunc(handler.completePayout))))))
	mux.Handle("POST /api/v3/admin/payouts/{identifier}/reject", handler.auth.RequireMutation(identity.RequireVerified(requireCommerceAdmin(identity.RequirePermission("admin_payouts_reject", http.HandlerFunc(handler.rejectPayout))))))
	mux.Handle("GET /api/v3/me/orders/{identifier}/tax-documents", handler.auth.RequireSession(identity.RequireVerified(http.HandlerFunc(handler.taxDocuments))))
	mux.Handle("GET /api/v3/admin/tax-rules", handler.auth.RequireSession(identity.RequireVerified(requireCommerceAdmin(identity.RequirePermission("admin_settings_financial", http.HandlerFunc(handler.taxRules))))))
	mux.Handle("POST /api/v3/admin/tax-rules", handler.auth.RequireMutation(identity.RequireVerified(requireCommerceAdmin(identity.RequirePermission("admin_settings_financial", http.HandlerFunc(handler.createTaxRule))))))
	mux.Handle("PATCH /api/v3/admin/tax-rules/{identifier}", handler.auth.RequireMutation(identity.RequireVerified(requireCommerceAdmin(identity.RequirePermission("admin_settings_financial", http.HandlerFunc(handler.updateTaxRule))))))
	mux.Handle("GET /api/v3/admin/tax-summary", handler.auth.RequireSession(identity.RequireVerified(requireCommerceAdmin(identity.RequirePermission("admin_sales_list", http.HandlerFunc(handler.taxSummary))))))
}

func (handler *Handler) taxDocuments(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if !uuidPattern.MatchString(identifier) && !orderReferencePattern.MatchString(identifier) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The order identifier is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.GetTaxDocuments(request.Context(), principal.ID, identifier)
	if errors.Is(err, ErrNotFound) {
		writeError(writer, http.StatusNotFound, "not_found", "No transaction receipt is available for this order.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "load tax documents", err)
		return
	}
	writer.Header().Set("Cache-Control", "private, no-store")
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) taxRules(writer http.ResponseWriter, request *http.Request) {
	values := request.URL.Query()
	country, class, status := strings.ToUpper(strings.TrimSpace(values.Get("country"))), strings.TrimSpace(values.Get("tax_class")), strings.TrimSpace(values.Get("status"))
	page, _ := strconv.Atoi(values.Get("page"))
	if page < 1 {
		page = 1
	}
	if (country != "" && !countryPattern.MatchString(country)) || !oneOfCommerce(class, "", "course", "bundle", "event_ticket", "meeting_package", "meeting_booking", "digital_product", "physical_product") || !oneOfCommerce(status, "", "active", "inactive") {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Tax rule filters are invalid.")
		return
	}
	result, err := handler.repository.ListTaxRules(request.Context(), TaxRuleQuery{CountryCode: country, TaxClass: class, Status: status, Page: page, PerPage: 20})
	if err != nil {
		handler.internalError(writer, request, "list tax rules", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result.Items, Meta: map[string]any{"api_version": "v3", "pagination": map[string]int{"current_page": result.Page, "last_page": result.Pages, "per_page": 20, "total": result.Total}}})
}

func (handler *Handler) createTaxRule(writer http.ResponseWriter, request *http.Request) {
	handler.mutateTaxRule(writer, request, "")
}

func (handler *Handler) updateTaxRule(writer http.ResponseWriter, request *http.Request) {
	handler.mutateTaxRule(writer, request, strings.TrimSpace(request.PathValue("identifier")))
}

func (handler *Handler) mutateTaxRule(writer http.ResponseWriter, request *http.Request, identifier string) {
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !uuidPattern.MatchString(key) || (identifier != "" && !uuidPattern.MatchString(identifier)) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The tax rule or idempotency identifier is invalid.")
		return
	}
	var input TaxRuleInput
	if !decodeCommerceJSON(writer, request, 12*1024, &input) {
		return
	}
	input.CountryCode = strings.ToUpper(strings.TrimSpace(input.CountryCode))
	input.TaxClass, input.Name, input.Status = strings.TrimSpace(input.TaxClass), strings.TrimSpace(input.Name), strings.TrimSpace(input.Status)
	from, fromErr := time.Parse(time.RFC3339, input.ValidFrom)
	var until time.Time
	var untilErr error
	if input.ValidUntil != "" {
		until, untilErr = time.Parse(time.RFC3339, input.ValidUntil)
	}
	if !countryPattern.MatchString(input.CountryCode) || !oneOfCommerce(input.TaxClass, "course", "bundle", "event_ticket", "meeting_package", "meeting_booking", "digital_product", "physical_product") || !runeRange(input.Name, 2, 120) || strings.ContainsAny(input.Name, "\r\n\x00") || input.RateBasisPoints < 0 || input.RateBasisPoints > 10000 || !oneOfCommerce(input.Status, "active", "inactive") || fromErr != nil || untilErr != nil || (!until.IsZero() && !until.After(from)) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The tax rule is invalid.")
		return
	}
	input.ValidFrom = from.UTC().Format(time.RFC3339Nano)
	if !until.IsZero() {
		input.ValidUntil = until.UTC().Format(time.RFC3339Nano)
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	var result TaxRule
	var err error
	statusCode := http.StatusCreated
	if identifier == "" {
		result, err = handler.repository.CreateTaxRule(request.Context(), principal.ID, key, input)
	} else {
		result, err = handler.repository.UpdateTaxRule(request.Context(), principal.ID, identifier, key, input)
		statusCode = http.StatusOK
	}
	if handler.writeMutationError(writer, request, err) {
		return
	}
	writeJSON(writer, statusCode, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) taxSummary(writer http.ResponseWriter, request *http.Request) {
	values := request.URL.Query()
	currency := strings.ToUpper(strings.TrimSpace(values.Get("currency")))
	start, startErr := time.Parse(time.RFC3339, strings.TrimSpace(values.Get("start")))
	end, endErr := time.Parse(time.RFC3339, strings.TrimSpace(values.Get("end")))
	if !currencyPattern.MatchString(currency) || startErr != nil || endErr != nil || !end.After(start) || end.Sub(start) > 370*24*time.Hour {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The tax reporting period is invalid.")
		return
	}
	result, err := handler.repository.GetTaxSummary(request.Context(), currency, start.UTC().Format(time.RFC3339Nano), end.UTC().Format(time.RFC3339Nano))
	if err != nil {
		handler.internalError(writer, request, "load tax summary", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) payoutSummary(writer http.ResponseWriter, request *http.Request) {
	currency := strings.ToUpper(strings.TrimSpace(request.URL.Query().Get("currency")))
	if !currencyPattern.MatchString(currency) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The payout currency is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.GetPayoutSummary(request.Context(), principal.ID, currency)
	if err != nil {
		handler.internalError(writer, request, "load payout summary", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) payouts(writer http.ResponseWriter, request *http.Request) {
	principal, _ := identity.PrincipalFromContext(request.Context())
	handler.listPayouts(writer, request, principal.ID, false)
}

func (handler *Handler) adminPayouts(writer http.ResponseWriter, request *http.Request) {
	handler.listPayouts(writer, request, "", true)
}

func (handler *Handler) listPayouts(writer http.ResponseWriter, request *http.Request, sellerID string, administrator bool) {
	values := request.URL.Query()
	status := strings.ToLower(strings.TrimSpace(values.Get("status")))
	currency := strings.ToUpper(strings.TrimSpace(values.Get("currency")))
	search := strings.TrimSpace(values.Get("search"))
	page, _ := strconv.Atoi(values.Get("page"))
	if page < 1 {
		page = 1
	}
	if !oneOfCommerce(status, "", "requested", "completed", "rejected") || (currency != "" && !currencyPattern.MatchString(currency)) || (!administrator && search != "") || utf8.RuneCountInString(search) > 160 || strings.ContainsAny(search, "\r\n\x00") {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Payout filters are invalid.")
		return
	}
	result, err := handler.repository.ListPayouts(request.Context(), PayoutQuery{SellerID: sellerID, Status: status, Currency: currency, Search: search, Page: page, PerPage: 20})
	if err != nil {
		handler.internalError(writer, request, "list payouts", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result.Items, Meta: map[string]any{"api_version": "v3", "pagination": map[string]int{"current_page": result.Page, "last_page": result.Pages, "per_page": 20, "total": result.Total}}})
}

func (handler *Handler) createPayout(writer http.ResponseWriter, request *http.Request) {
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !uuidPattern.MatchString(key) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Idempotency-Key must be a UUID.")
		return
	}
	var input PayoutRequestInput
	if !decodeCommerceJSON(writer, request, 8*1024, &input) {
		return
	}
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	input.DestinationLabel = strings.TrimSpace(input.DestinationLabel)
	if input.AmountMinor <= 0 || !currencyPattern.MatchString(input.Currency) || !runeRange(input.DestinationLabel, 3, 160) || strings.ContainsAny(input.DestinationLabel, "\r\n\x00") {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The payout request is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.CreatePayout(request.Context(), principal.ID, key, input)
	if handler.writeMutationError(writer, request, err) {
		return
	}
	writeJSON(writer, http.StatusCreated, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) completePayout(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !uuidPattern.MatchString(identifier) || !uuidPattern.MatchString(key) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The payout or idempotency identifier is invalid.")
		return
	}
	var input struct {
		Provider          string `json:"provider"`
		ProviderReference string `json:"provider_reference"`
		CompletedAt       string `json:"completed_at"`
	}
	if !decodeCommerceJSON(writer, request, 8*1024, &input) {
		return
	}
	input.Provider = strings.ToLower(strings.TrimSpace(input.Provider))
	input.ProviderReference = strings.TrimSpace(input.ProviderReference)
	completedAt, err := time.Parse(time.RFC3339, input.CompletedAt)
	if !paymentProviderPattern.MatchString(input.Provider) || !payoutReferencePattern.MatchString(input.ProviderReference) || err != nil || completedAt.After(time.Now().Add(5*time.Minute)) || completedAt.Before(time.Now().AddDate(0, -1, 0)) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The payout completion proof is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.ReviewPayout(request.Context(), principal.ID, identifier, key, PayoutDecision{Action: "complete", Provider: input.Provider, ProviderReference: input.ProviderReference, CompletedAt: completedAt.UTC().Format(time.RFC3339)})
	if handler.writeMutationError(writer, request, err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) rejectPayout(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !uuidPattern.MatchString(identifier) || !uuidPattern.MatchString(key) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The payout or idempotency identifier is invalid.")
		return
	}
	var input struct {
		Reason string `json:"reason"`
	}
	if !decodeCommerceJSON(writer, request, 8*1024, &input) {
		return
	}
	input.Reason = strings.TrimSpace(input.Reason)
	if !runeRange(input.Reason, 3, 1000) || strings.ContainsAny(input.Reason, "\x00") {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "A valid rejection reason is required.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.ReviewPayout(request.Context(), principal.ID, identifier, key, PayoutDecision{Action: "reject", Reason: input.Reason})
	if handler.writeMutationError(writer, request, err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) eventPasses(writer http.ResponseWriter, request *http.Request) {
	values := request.URL.Query()
	status := strings.TrimSpace(values.Get("status"))
	page, _ := strconv.Atoi(values.Get("page"))
	if page < 1 {
		page = 1
	}
	if !oneOfCommerce(status, "", "active", "refunded", "cancelled") {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Event ticket filters are invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.ListEventPasses(request.Context(), EventPassQuery{AccountID: principal.ID, Status: status, Locale: requestLocale(request), Page: page, PerPage: 12})
	if handler.writeMutationError(writer, request, err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result.Items, Meta: map[string]any{"api_version": "v3", "pagination": map[string]int{"current_page": result.Page, "last_page": result.Pages, "per_page": 12, "total": result.Total}}})
}

func (handler *Handler) eventPass(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if !uuidPattern.MatchString(identifier) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The event ticket identifier must be valid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	item, err := handler.repository.GetEventPass(request.Context(), principal.ID, identifier, requestLocale(request))
	if handler.writeMutationError(writer, request, err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: item, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) eventAttendees(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	values := request.URL.Query()
	status, search := strings.TrimSpace(values.Get("status")), strings.TrimSpace(values.Get("search"))
	page, _ := strconv.Atoi(values.Get("page"))
	if page < 1 {
		page = 1
	}
	if !identifierPattern.MatchString(identifier) || !oneOfCommerce(status, "", "pending", "checked_in", "active", "refunded", "cancelled") || utf8.RuneCountInString(search) > 160 || strings.ContainsAny(search, "\r\n\x00") {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Event attendee filters are invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.ListEventAttendees(request.Context(), EventAttendeeQuery{ActorID: principal.ID, EventIdentifier: identifier, Status: status, Search: search, Locale: requestLocale(request), AllowAdministrator: hasCommerceRole(principal, "admin"), Page: page, PerPage: 30})
	if handler.writeMutationError(writer, request, err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result.Items, Meta: map[string]any{"api_version": "v3", "event": map[string]string{"public_id": result.EventID, "slug": result.EventSlug, "title": result.EventTitle}, "pagination": map[string]int{"current_page": result.Page, "last_page": result.Pages, "per_page": 30, "total": result.Total}}})
}

type eventCheckInInput struct {
	TicketPublicID string `json:"ticket_public_id"`
	Token          string `json:"token"`
}

func (handler *Handler) checkInEventTicket(writer http.ResponseWriter, request *http.Request) {
	identifier, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !identifierPattern.MatchString(identifier) || !uuidPattern.MatchString(key) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The event and idempotency identifiers must be valid.")
		return
	}
	var input eventCheckInInput
	if !decodeCommerceJSON(writer, request, 4*1024, &input) {
		return
	}
	input.TicketPublicID, input.Token = strings.TrimSpace(input.TicketPublicID), strings.TrimSpace(input.Token)
	if !uuidPattern.MatchString(input.TicketPublicID) || !eventPassQRTokenShape(input.Token) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The ticket QR proof is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.CheckInEventTicket(request.Context(), EventCheckInCommand{ActorID: principal.ID, EventIdentifier: identifier, TicketPublicID: input.TicketPublicID, Token: input.Token, RequestID: key, AllowAdministrator: hasCommerceRole(principal, "admin")})
	if handler.writeMutationError(writer, request, err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) discountCodes(writer http.ResponseWriter, request *http.Request) {
	values := request.URL.Query()
	status, search := strings.TrimSpace(values.Get("status")), strings.TrimSpace(values.Get("search"))
	page, _ := strconv.Atoi(values.Get("page"))
	if page < 1 {
		page = 1
	}
	if !oneOfCommerce(status, "", "active", "inactive") || utf8.RuneCountInString(search) > 160 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Discount code filters are invalid.")
		return
	}
	result, err := handler.repository.ListDiscountCodes(request.Context(), DiscountCodeAdminQuery{Status: status, Search: search, Page: page, PerPage: 20})
	if err != nil {
		handler.internalError(writer, request, "list discount codes", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result.Items, Meta: map[string]any{"api_version": "v3", "pagination": map[string]int{"current_page": result.Page, "last_page": result.Pages, "per_page": 20, "total": result.Total}}})
}

func (handler *Handler) createDiscountCode(writer http.ResponseWriter, request *http.Request) {
	handler.mutateDiscountCode(writer, request, true)
}

func (handler *Handler) updateDiscountCode(writer http.ResponseWriter, request *http.Request) {
	handler.mutateDiscountCode(writer, request, false)
}

func (handler *Handler) mutateDiscountCode(writer http.ResponseWriter, request *http.Request, create bool) {
	key, identifier := strings.TrimSpace(request.Header.Get("Idempotency-Key")), strings.TrimSpace(request.PathValue("identifier"))
	if !uuidPattern.MatchString(key) || (!create && !uuidPattern.MatchString(identifier)) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The discount code and idempotency identifiers must be valid.")
		return
	}
	var input DiscountCodeAdminInput
	if !decodeCommerceJSON(writer, request, 32*1024, &input) {
		return
	}
	input.Title, input.Code = strings.TrimSpace(input.Title), strings.TrimSpace(input.Code)
	input.Status, input.DiscountType = strings.TrimSpace(input.Status), strings.TrimSpace(input.DiscountType)
	input.Source, input.UserScope, input.Currency = strings.TrimSpace(input.Source), strings.TrimSpace(input.UserScope), strings.ToUpper(strings.TrimSpace(input.Currency))
	startsAt, startErr := time.Parse(time.RFC3339, strings.TrimSpace(input.StartsAt))
	expiresAt, expiryErr := time.Parse(time.RFC3339, strings.TrimSpace(input.ExpiresAt))
	rawCourseCount, rawAccountCount := len(input.CourseIDs), len(input.AccountIDs)
	input.CourseIDs = uniqueCommerceUUIDs(input.CourseIDs)
	input.AccountIDs = uniqueCommerceUUIDs(input.AccountIDs)
	invalidRelationIDs := rawCourseCount > 0 && input.CourseIDs == nil || rawAccountCount > 0 && input.AccountIDs == nil
	validValue := (input.DiscountType == "percentage" && input.Percent != nil && *input.Percent >= 1 && *input.Percent <= 100 && input.AmountMinor == nil) ||
		(input.DiscountType == "fixed_amount" && input.AmountMinor != nil && *input.AmountMinor > 0 && input.Percent == nil)
	validRelations := (input.Source == "all" && len(input.CourseIDs) == 0 || input.Source == "course" && len(input.CourseIDs) > 0) &&
		(input.UserScope == "all_users" && len(input.AccountIDs) == 0 || input.UserScope == "special_users" && len(input.AccountIDs) > 0)
	validAmounts := input.MinimumOrderMinor >= 0 && input.MinimumOrderMinor <= 1_000_000_000_000_000 && (input.MaxAmountMinor == nil || *input.MaxAmountMinor > 0 && *input.MaxAmountMinor <= 1_000_000_000_000_000)
	if !runeRange(input.Title, 1, 160) || !couponCodePattern.MatchString(input.Code) || !oneOfCommerce(input.Status, "active", "inactive") ||
		!oneOfCommerce(input.DiscountType, "percentage", "fixed_amount") || !oneOfCommerce(input.Source, "all", "course") || !oneOfCommerce(input.UserScope, "all_users", "special_users") ||
		!currencyPattern.MatchString(input.Currency) || !validValue || !validRelations || !validAmounts || invalidRelationIDs || input.UsageLimit < 1 || input.UsageLimit > 1_000_000 ||
		startErr != nil || expiryErr != nil || !expiresAt.After(startsAt) || len(input.CourseIDs) > 100 || len(input.AccountIDs) > 100 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Discount code fields are invalid.")
		return
	}
	input.StartsAt, input.ExpiresAt = startsAt.UTC().Format(time.RFC3339Nano), expiresAt.UTC().Format(time.RFC3339Nano)
	principal, _ := identity.PrincipalFromContext(request.Context())
	var item DiscountCodeAdmin
	var err error
	status := http.StatusOK
	if create {
		item, err = handler.repository.CreateDiscountCode(request.Context(), principal.ID, key, input)
		status = http.StatusCreated
	} else {
		item, err = handler.repository.UpdateDiscountCode(request.Context(), principal.ID, identifier, key, input)
	}
	if handler.writeMutationError(writer, request, err) {
		return
	}
	writeJSON(writer, status, envelope{Success: true, Data: item, Meta: map[string]string{"api_version": "v3"}})
}

func requireCommerceAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		principal, ok := identity.PrincipalFromContext(request.Context())
		if !ok || !hasCommerceRole(principal, "admin") {
			writeError(writer, http.StatusForbidden, "forbidden", "Administrator access is required.")
			return
		}
		next.ServeHTTP(writer, request)
	})
}

type offlinePaymentInput struct {
	PaymentAccountID string `json:"payment_account_id"`
	ReferenceNumber  string `json:"reference_number"`
	PaidAt           string `json:"paid_at"`
	AttachmentPath   string `json:"attachment_path"`
}

func (handler *Handler) submitOfflinePayment(writer http.ResponseWriter, request *http.Request) {
	identifier, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if (!uuidPattern.MatchString(identifier) && !orderReferencePattern.MatchString(identifier)) || !uuidPattern.MatchString(key) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The order and idempotency identifiers must be valid.")
		return
	}
	var input offlinePaymentInput
	if !decodeCommerceJSON(writer, request, 16*1024, &input) {
		return
	}
	input.PaymentAccountID, input.ReferenceNumber = strings.TrimSpace(input.PaymentAccountID), strings.TrimSpace(input.ReferenceNumber)
	input.PaidAt, input.AttachmentPath = strings.TrimSpace(input.PaidAt), strings.TrimSpace(input.AttachmentPath)
	paidAt, err := time.Parse(time.RFC3339, input.PaidAt)
	if !uuidPattern.MatchString(input.PaymentAccountID) || !runeRange(input.ReferenceNumber, 1, 128) || strings.ContainsAny(input.ReferenceNumber, "\r\n\x00") || err != nil || paidAt.Before(time.Now().AddDate(-5, 0, 0)) || paidAt.After(time.Now().Add(24*time.Hour)) || !safePrivatePaymentPath(input.AttachmentPath) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Offline payment evidence is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	order, err := handler.repository.SubmitOfflinePayment(request.Context(), principal.ID, identifier, key, OfflinePaymentSubmit{PaymentAccountID: input.PaymentAccountID, ReferenceNumber: input.ReferenceNumber, PaidAt: paidAt.UTC().Format(time.RFC3339Nano), AttachmentPath: input.AttachmentPath}, requestLocale(request))
	if handler.writeMutationError(writer, request, err) {
		return
	}
	writeJSON(writer, http.StatusCreated, envelope{Success: true, Data: order, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) offlinePaymentAccounts(writer http.ResponseWriter, request *http.Request) {
	items, err := handler.repository.ListOfflinePaymentAccounts(request.Context(), requestLocale(request))
	if err != nil {
		handler.internalError(writer, request, "list offline payment accounts", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: items, Meta: map[string]string{"api_version": "v3"}})
}

type offlineAccountInput struct {
	Locale         string            `json:"locale"`
	Title          string            `json:"title"`
	Instructions   string            `json:"instructions"`
	Logo           string            `json:"logo"`
	Currency       string            `json:"currency"`
	AccountDetails map[string]string `json:"account_details"`
}

func (handler *Handler) createOfflinePaymentAccount(writer http.ResponseWriter, request *http.Request) {
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !uuidPattern.MatchString(key) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Idempotency-Key must be a UUID.")
		return
	}
	var input offlineAccountInput
	if !decodeCommerceJSON(writer, request, 24*1024, &input) {
		return
	}
	input.Locale, input.Title, input.Instructions = strings.ToLower(strings.TrimSpace(input.Locale)), strings.TrimSpace(input.Title), strings.TrimSpace(input.Instructions)
	input.Logo, input.Currency, input.AccountDetails = strings.TrimSpace(input.Logo), strings.ToUpper(strings.TrimSpace(input.Currency)), normalizePaymentDetails(input.AccountDetails)
	if !regexp.MustCompile(`^[a-z]{2}(?:-[A-Za-z0-9]{2,8})*$`).MatchString(input.Locale) || !runeRange(input.Title, 1, 160) || !runeRange(input.Instructions, 0, 10000) || !safeCommerceAsset(input.Logo) || (input.Currency != "" && !currencyPattern.MatchString(input.Currency)) || !validPaymentDetails(input.AccountDetails) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Offline payment account fields are invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	item, err := handler.repository.CreateOfflinePaymentAccount(request.Context(), principal.ID, key, OfflinePaymentAccountCreate{Locale: input.Locale, Title: input.Title, Instructions: input.Instructions, Logo: input.Logo, Currency: input.Currency, AccountDetails: input.AccountDetails})
	if handler.writeMutationError(writer, request, err) {
		return
	}
	writeJSON(writer, http.StatusCreated, envelope{Success: true, Data: item, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) offlinePayments(writer http.ResponseWriter, request *http.Request) {
	values := request.URL.Query()
	status, search := strings.TrimSpace(values.Get("status")), strings.TrimSpace(values.Get("search"))
	page, _ := strconv.Atoi(values.Get("page"))
	if page < 1 {
		page = 1
	}
	if !oneOfCommerce(status, "", "submitted", "approved", "rejected", "refunded") || utf8.RuneCountInString(search) > 255 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Offline payment filters are invalid.")
		return
	}
	result, err := handler.repository.ListOfflinePayments(request.Context(), OfflinePaymentQuery{Status: status, Search: search, Locale: requestLocale(request), Page: page, PerPage: 20})
	if err != nil {
		handler.internalError(writer, request, "list offline payments", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result.Items, Meta: map[string]any{"api_version": "v3", "pagination": map[string]int{"current_page": result.Page, "last_page": result.Pages, "per_page": 20, "total": result.Total}}})
}

type offlineReviewInput struct {
	Reason string `json:"reason"`
}

func (handler *Handler) approveOfflinePayment(writer http.ResponseWriter, request *http.Request) {
	handler.reviewOfflinePayment(writer, request, "approve")
}

func (handler *Handler) rejectOfflinePayment(writer http.ResponseWriter, request *http.Request) {
	handler.reviewOfflinePayment(writer, request, "reject")
}

func (handler *Handler) reviewOfflinePayment(writer http.ResponseWriter, request *http.Request, decision string) {
	id, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !uuidPattern.MatchString(id) || !uuidPattern.MatchString(key) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The payment and idempotency identifiers must be valid.")
		return
	}
	var input offlineReviewInput
	if !decodeCommerceJSON(writer, request, 4*1024, &input) {
		return
	}
	input.Reason = strings.TrimSpace(input.Reason)
	if !runeRange(input.Reason, 0, 1000) || (decision == "reject" && !runeRange(input.Reason, 3, 1000)) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "A rejection reason is required.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	item, err := handler.repository.ReviewOfflinePayment(request.Context(), principal.ID, id, key, OfflinePaymentReview{Decision: decision, Reason: input.Reason})
	if handler.writeMutationError(writer, request, err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: item, Meta: map[string]string{"api_version": "v3"}})
}

type offlineRefundInput struct {
	ReferenceNumber string `json:"reference_number"`
	Reason          string `json:"reason"`
	RefundedAt      string `json:"refunded_at"`
	RestockProducts bool   `json:"restock_products"`
}

func (handler *Handler) refundOfflinePayment(writer http.ResponseWriter, request *http.Request) {
	id, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !uuidPattern.MatchString(id) || !uuidPattern.MatchString(key) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The payment and idempotency identifiers must be valid.")
		return
	}
	var input offlineRefundInput
	if !decodeCommerceJSON(writer, request, 8*1024, &input) {
		return
	}
	input.ReferenceNumber, input.Reason, input.RefundedAt = strings.TrimSpace(input.ReferenceNumber), strings.TrimSpace(input.Reason), strings.TrimSpace(input.RefundedAt)
	refundedAt, err := time.Parse(time.RFC3339, input.RefundedAt)
	if !runeRange(input.ReferenceNumber, 1, 128) || strings.ContainsAny(input.ReferenceNumber, "\r\n\x00") || !runeRange(input.Reason, 3, 1000) || err != nil || refundedAt.Before(time.Now().AddDate(-5, 0, 0)) || refundedAt.After(time.Now().Add(24*time.Hour)) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Refund evidence is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	refund, err := handler.repository.RefundOfflinePayment(request.Context(), principal.ID, id, key, OfflineRefundCreate{ReferenceNumber: input.ReferenceNumber, Reason: input.Reason, RefundedAt: refundedAt.UTC().Format(time.RFC3339Nano), RestockProducts: input.RestockProducts})
	if handler.writeMutationError(writer, request, err) {
		return
	}
	writeJSON(writer, http.StatusCreated, envelope{Success: true, Data: refund, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) createOrder(writer http.ResponseWriter, request *http.Request) {
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !uuidPattern.MatchString(key) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Idempotency-Key must be a UUID.")
		return
	}
	decoder := json.NewDecoder(io.LimitReader(request.Body, 8192))
	decoder.DisallowUnknownFields()
	var input CheckoutInput
	if err := decoder.Decode(&input); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The checkout payload is invalid.")
		return
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The checkout payload must contain one JSON object.")
		return
	}
	input.Currency, input.CouponCode, input.ItemKind, input.TaxCountry = strings.ToUpper(strings.TrimSpace(input.Currency)), strings.TrimSpace(input.CouponCode), strings.ToLower(strings.TrimSpace(input.ItemKind)), strings.ToUpper(strings.TrimSpace(input.TaxCountry))
	if input.ItemKind == "" {
		input.ItemKind = "course"
	}
	if input.ShippingAddress != nil {
		normalizeShippingAddress(input.ShippingAddress)
		if input.TaxCountry == "" {
			input.TaxCountry = input.ShippingAddress.CountryCode
		}
	}
	if !currencyPattern.MatchString(input.Currency) || (input.TaxCountry != "" && !countryPattern.MatchString(input.TaxCountry)) || !oneOfCommerce(input.ItemKind, "course", "product", "bundle", "event_ticket", "meeting_package", "meeting_booking") || (input.CouponCode != "" && (!couponCodePattern.MatchString(input.CouponCode) || input.ItemKind != "course")) || (input.ItemKind != "product" && input.ShippingAddress != nil) || (input.ShippingAddress != nil && (!validShippingAddress(*input.ShippingAddress) || input.TaxCountry != input.ShippingAddress.CountryCode)) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Currency must use a three-letter ISO code.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.CreateOrder(request.Context(), principal.ID, key, input, requestLocale(request))
	if handler.writeMutationError(writer, request, err) {
		return
	}
	status := http.StatusCreated
	if result.Reused {
		status = http.StatusOK
	}
	writeJSON(writer, status, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) validateCoupon(writer http.ResponseWriter, request *http.Request) {
	var input CheckoutInput
	if !decodeCommerceJSON(writer, request, 4*1024, &input) {
		return
	}
	input.Currency, input.CouponCode = strings.ToUpper(strings.TrimSpace(input.Currency)), strings.TrimSpace(input.CouponCode)
	if !currencyPattern.MatchString(input.Currency) || !couponCodePattern.MatchString(input.CouponCode) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The coupon and currency are invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	preview, err := handler.repository.ValidateCoupon(request.Context(), principal.ID, input, requestLocale(request))
	if handler.writeMutationError(writer, request, err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: preview, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) showOrder(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if !uuidPattern.MatchString(identifier) && !orderReferencePattern.MatchString(identifier) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The order identifier is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	order, err := handler.repository.GetOrder(request.Context(), principal.ID, identifier, requestLocale(request))
	if errors.Is(err, ErrNotFound) {
		writeError(writer, http.StatusNotFound, "order_not_found", "The order is unavailable.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "load order", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: order, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) purchases(writer http.ResponseWriter, request *http.Request) {
	values := request.URL.Query()
	status := strings.TrimSpace(values.Get("status"))
	page, _ := strconv.Atoi(values.Get("page"))
	if page < 1 {
		page = 1
	}
	if !oneOfCommerce(status, "", "active", "refunded") {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Purchase filters are invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.ListPurchases(request.Context(), PurchaseQuery{AccountID: principal.ID, Status: status, Locale: requestLocale(request), Page: page, PerPage: 12})
	if err != nil {
		handler.internalError(writer, request, "list purchases", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result.Items, Meta: map[string]any{"api_version": "v3", "pagination": map[string]int{"current_page": result.Page, "last_page": result.Pages, "per_page": 12, "total": result.Total}}})
}

func (handler *Handler) productFulfillments(writer http.ResponseWriter, request *http.Request) {
	values := request.URL.Query()
	status := strings.TrimSpace(values.Get("status"))
	page, _ := strconv.Atoi(values.Get("page"))
	if page < 1 {
		page = 1
	}
	if !oneOfCommerce(status, "", "pending", "processing", "shipped", "delivered") {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Fulfillment filters are invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.ListProductFulfillments(request.Context(), ProductFulfillmentQuery{SellerID: principal.ID, Status: status, Locale: requestLocale(request), Page: page, PerPage: 20})
	if err != nil {
		handler.internalError(writer, request, "list product fulfillments", err)
		return
	}
	writer.Header().Set("Cache-Control", "private, no-store")
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result.Items, Meta: map[string]any{"api_version": "v3", "pagination": map[string]int{"current_page": result.Page, "last_page": result.Pages, "per_page": 20, "total": result.Total}}})
}

func (handler *Handler) updateProductFulfillment(writer http.ResponseWriter, request *http.Request) {
	identifier, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !uuidPattern.MatchString(identifier) || !uuidPattern.MatchString(key) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The fulfillment and idempotency identifiers must be valid.")
		return
	}
	var input struct {
		Status string `json:"status"`
	}
	if !decodeCommerceJSON(writer, request, 1024, &input) {
		return
	}
	input.Status = strings.TrimSpace(input.Status)
	if !oneOfCommerce(input.Status, "processing", "shipped", "delivered") {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The fulfillment status is invalid.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	item, err := handler.repository.UpdateProductFulfillment(request.Context(), principal.ID, identifier, key, input.Status, requestLocale(request))
	if handler.writeMutationError(writer, request, err) {
		return
	}
	writer.Header().Set("Cache-Control", "private, no-store")
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: item, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) financialTransactions(writer http.ResponseWriter, request *http.Request) {
	values := request.URL.Query()
	currency, eventType, search := strings.ToUpper(strings.TrimSpace(values.Get("currency"))), strings.TrimSpace(values.Get("event_type")), strings.TrimSpace(values.Get("search"))
	page, _ := strconv.Atoi(values.Get("page"))
	if page < 1 {
		page = 1
	}
	if (currency != "" && !currencyPattern.MatchString(currency)) || !oneOfCommerce(eventType, "", "payment_captured", "refund_completed", "payout_completed") || utf8.RuneCountInString(search) > 128 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Financial transaction filters are invalid.")
		return
	}
	result, err := handler.repository.ListFinancialTransactions(request.Context(), FinancialTransactionQuery{Currency: currency, EventType: eventType, Search: search, Page: page, PerPage: 20})
	if err != nil {
		handler.internalError(writer, request, "list financial transactions", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result.Items, Meta: map[string]any{"api_version": "v3", "pagination": map[string]int{"current_page": result.Page, "last_page": result.Pages, "per_page": 20, "total": result.Total}}})
}

func (handler *Handler) paymentReconciliations(writer http.ResponseWriter, request *http.Request) {
	values := request.URL.Query()
	provider, status := strings.ToLower(strings.TrimSpace(values.Get("provider"))), strings.TrimSpace(values.Get("status"))
	page, _ := strconv.Atoi(values.Get("page"))
	if page < 1 {
		page = 1
	}
	if (provider != "" && !paymentProviderPattern.MatchString(provider)) || !oneOfCommerce(status, "", "balanced", "review_required") {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Payment reconciliation filters are invalid.")
		return
	}
	result, err := handler.repository.ListPaymentReconciliations(request.Context(), PaymentReconciliationQuery{Provider: provider, Status: status, Page: page, PerPage: 20})
	if err != nil {
		handler.internalError(writer, request, "list payment reconciliations", err)
		return
	}
	writer.Header().Set("Cache-Control", "private, no-store")
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result.Items, Meta: map[string]any{"api_version": "v3", "pagination": map[string]int{"current_page": result.Page, "last_page": result.Pages, "per_page": 20, "total": result.Total}}})
}

func (handler *Handler) paymentReconciliation(writer http.ResponseWriter, request *http.Request) {
	identifier := strings.TrimSpace(request.PathValue("identifier"))
	if !uuidPattern.MatchString(identifier) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The reconciliation identifier is invalid.")
		return
	}
	result, err := handler.repository.GetPaymentReconciliation(request.Context(), identifier)
	if errors.Is(err, ErrNotFound) {
		writeError(writer, http.StatusNotFound, "reconciliation_not_found", "Payment reconciliation not found.")
		return
	}
	if err != nil {
		handler.internalError(writer, request, "load payment reconciliation", err)
		return
	}
	writer.Header().Set("Cache-Control", "private, no-store")
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) createPaymentReconciliation(writer http.ResponseWriter, request *http.Request) {
	key := strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !uuidPattern.MatchString(key) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Idempotency-Key must be a UUID.")
		return
	}
	var input PaymentReconciliationInput
	if !decodeCommerceJSON(writer, request, 512*1024, &input) {
		return
	}
	input.Provider = strings.ToLower(strings.TrimSpace(input.Provider))
	input.StatementReference = strings.TrimSpace(input.StatementReference)
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	start, startErr := time.Parse(time.RFC3339, input.PeriodStart)
	end, endErr := time.Parse(time.RFC3339, input.PeriodEnd)
	if !paymentProviderPattern.MatchString(input.Provider) || !runeRange(input.StatementReference, 1, 191) || strings.ContainsAny(input.StatementReference, "\r\n\x00") || !currencyPattern.MatchString(input.Currency) || startErr != nil || endErr != nil || !end.After(start) || end.Sub(start) > 32*24*time.Hour || len(input.Records) > 2000 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The payment statement is invalid.")
		return
	}
	seen := make(map[string]struct{}, len(input.Records))
	for index := range input.Records {
		record := &input.Records[index]
		record.ProviderReference = strings.TrimSpace(record.ProviderReference)
		record.Status = strings.ToLower(strings.TrimSpace(record.Status))
		record.Currency = strings.ToUpper(strings.TrimSpace(record.Currency))
		if !runeRange(record.ProviderReference, 1, 191) || strings.ContainsAny(record.ProviderReference, "\r\n\x00") || !oneOfCommerce(record.Status, "captured", "refunded", "failed", "cancelled") || record.AmountMinor <= 0 || record.Currency != input.Currency {
			writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "A payment statement record is invalid.")
			return
		}
		if _, duplicate := seen[record.ProviderReference]; duplicate {
			writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Provider references must be unique in one statement.")
			return
		}
		seen[record.ProviderReference] = struct{}{}
	}
	sort.Slice(input.Records, func(i, j int) bool { return input.Records[i].ProviderReference < input.Records[j].ProviderReference })
	input.PeriodStart, input.PeriodEnd = start.UTC().Format(time.RFC3339), end.UTC().Format(time.RFC3339)
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.CreatePaymentReconciliation(request.Context(), principal.ID, key, input)
	if handler.writeMutationError(writer, request, err) {
		return
	}
	writer.Header().Set("Cache-Control", "private, no-store")
	writeJSON(writer, http.StatusCreated, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) show(writer http.ResponseWriter, request *http.Request) {
	principal, _ := identity.PrincipalFromContext(request.Context())
	cart, err := handler.repository.GetCart(request.Context(), principal.ID, requestLocale(request))
	if err != nil {
		handler.internalError(writer, request, "load cart", err)
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: cart, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) addCourse(writer http.ResponseWriter, request *http.Request) {
	identifier, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !identifierPattern.MatchString(identifier) || !uuidPattern.MatchString(key) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The course and Idempotency-Key identifiers must be valid.")
		return
	}
	if !emptyBody(request) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The cart mutation payload must be an empty JSON object.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.AddCourse(request.Context(), principal.ID, identifier, key, requestLocale(request))
	if handler.writeMutationError(writer, request, err) {
		return
	}
	status := http.StatusOK
	if result.Created {
		status = http.StatusCreated
	}
	writeJSON(writer, status, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) addBundle(writer http.ResponseWriter, request *http.Request) {
	identifier, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !identifierPattern.MatchString(identifier) || !uuidPattern.MatchString(key) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The bundle and Idempotency-Key identifiers must be valid.")
		return
	}
	if !emptyBody(request) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The cart mutation payload must be an empty JSON object.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.AddBundle(request.Context(), principal.ID, identifier, key, requestLocale(request))
	if handler.writeMutationError(writer, request, err) {
		return
	}
	status := http.StatusOK
	if result.Created {
		status = http.StatusCreated
	}
	writeJSON(writer, status, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) addProduct(writer http.ResponseWriter, request *http.Request) {
	identifier, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !identifierPattern.MatchString(identifier) || !uuidPattern.MatchString(key) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The product and Idempotency-Key identifiers must be valid.")
		return
	}
	var input struct {
		Quantity int `json:"quantity"`
	}
	if !decodeCommerceJSON(writer, request, 1024, &input) {
		return
	}
	if input.Quantity < 1 || input.Quantity > 99 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Quantity must be between 1 and 99.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.AddProduct(request.Context(), principal.ID, identifier, input.Quantity, key, requestLocale(request))
	if handler.writeMutationError(writer, request, err) {
		return
	}
	status := http.StatusOK
	if result.Created {
		status = http.StatusCreated
	}
	writeJSON(writer, status, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) addEventTicket(writer http.ResponseWriter, request *http.Request) {
	identifier, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !uuidPattern.MatchString(identifier) || !uuidPattern.MatchString(key) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The event ticket and Idempotency-Key identifiers must be valid.")
		return
	}
	var input struct {
		Quantity int `json:"quantity"`
	}
	if !decodeCommerceJSON(writer, request, 1024, &input) {
		return
	}
	if input.Quantity < 1 || input.Quantity > 99 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Quantity must be between 1 and 99.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.AddEventTicket(request.Context(), principal.ID, identifier, input.Quantity, key, requestLocale(request))
	if handler.writeMutationError(writer, request, err) {
		return
	}
	status := http.StatusOK
	if result.Created {
		status = http.StatusCreated
	}
	writeJSON(writer, status, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) addMeetingPackage(writer http.ResponseWriter, request *http.Request) {
	identifier, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !uuidPattern.MatchString(identifier) || !uuidPattern.MatchString(key) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The meeting package and Idempotency-Key identifiers must be valid.")
		return
	}
	if !emptyBody(request) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The cart mutation payload must be an empty JSON object.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.AddMeetingPackage(request.Context(), principal.ID, identifier, key, requestLocale(request))
	if handler.writeMutationError(writer, request, err) {
		return
	}
	status := http.StatusOK
	if result.Created {
		status = http.StatusCreated
	}
	writeJSON(writer, status, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) acquireMeetingPackage(writer http.ResponseWriter, request *http.Request) {
	identifier, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !uuidPattern.MatchString(identifier) || !uuidPattern.MatchString(key) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The meeting package and Idempotency-Key identifiers must be valid.")
		return
	}
	if !emptyBody(request) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The acquisition payload must be an empty JSON object.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.AcquireMeetingPackage(request.Context(), principal.ID, identifier, key, requestLocale(request))
	if handler.writeMutationError(writer, request, err) {
		return
	}
	status := http.StatusCreated
	if result.Reused {
		status = http.StatusOK
	}
	writeJSON(writer, status, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) updateItemQuantity(writer http.ResponseWriter, request *http.Request) {
	identifier, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !uuidPattern.MatchString(identifier) || !uuidPattern.MatchString(key) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The cart item and Idempotency-Key identifiers must be valid.")
		return
	}
	var input struct {
		Quantity int `json:"quantity"`
	}
	if !decodeCommerceJSON(writer, request, 1024, &input) {
		return
	}
	if input.Quantity < 1 || input.Quantity > 99 {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "Quantity must be between 1 and 99.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.UpdateItemQuantity(request.Context(), principal.ID, identifier, input.Quantity, key, requestLocale(request))
	if handler.writeMutationError(writer, request, err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) removeItem(writer http.ResponseWriter, request *http.Request) {
	identifier, key := strings.TrimSpace(request.PathValue("identifier")), strings.TrimSpace(request.Header.Get("Idempotency-Key"))
	if !uuidPattern.MatchString(identifier) || !uuidPattern.MatchString(key) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The cart item and Idempotency-Key identifiers must be valid.")
		return
	}
	if !emptyBody(request) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The cart mutation payload must be an empty JSON object.")
		return
	}
	principal, _ := identity.PrincipalFromContext(request.Context())
	result, err := handler.repository.RemoveItem(request.Context(), principal.ID, identifier, key, requestLocale(request))
	if handler.writeMutationError(writer, request, err) {
		return
	}
	writeJSON(writer, http.StatusOK, envelope{Success: true, Data: result, Meta: map[string]string{"api_version": "v3"}})
}

func (handler *Handler) writeMutationError(writer http.ResponseWriter, request *http.Request, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, ErrNotFound):
		writeError(writer, http.StatusNotFound, "resource_not_found", "The requested resource is unavailable.")
	case errors.Is(err, ErrCourseFree):
		writeError(writer, http.StatusUnprocessableEntity, "course_is_free", "Use free enrollment for this course.")
	case errors.Is(err, ErrCourseOwner):
		writeError(writer, http.StatusUnprocessableEntity, "course_owner_purchase_invalid", "You cannot purchase a course you own or teach.")
	case errors.Is(err, ErrCourseAlreadyOwned):
		writeError(writer, http.StatusConflict, "course_already_owned", "You already have active access to this course.")
	case errors.Is(err, ErrCourseUnavailable):
		writeError(writer, http.StatusConflict, "course_purchase_closed", "This course is no longer available for purchase.")
	case errors.Is(err, ErrCourseCapacity):
		writeError(writer, http.StatusConflict, "course_capacity_reached", "This course has reached its enrollment capacity.")
	case errors.Is(err, ErrCoursePrerequisite):
		writeError(writer, http.StatusConflict, "course_prerequisite_required", "Complete the required course access before adding this course.")
	case errors.Is(err, ErrBundleFree):
		writeError(writer, http.StatusUnprocessableEntity, "bundle_is_free", "Free bundles require a dedicated enrollment flow.")
	case errors.Is(err, ErrBundleOwner):
		writeError(writer, http.StatusUnprocessableEntity, "bundle_owner_purchase_invalid", "You cannot purchase a bundle you own or teach.")
	case errors.Is(err, ErrBundleAlreadyOwned):
		writeError(writer, http.StatusConflict, "bundle_already_owned", "You already have active access to this bundle.")
	case errors.Is(err, ErrBundleUnavailable):
		writeError(writer, http.StatusConflict, "bundle_purchase_closed", "This bundle is no longer available for purchase.")
	case errors.Is(err, ErrBundleEmpty):
		writeError(writer, http.StatusConflict, "bundle_courses_unavailable", "This bundle has no complete public course set.")
	case errors.Is(err, ErrMeetingPackageFree):
		writeError(writer, http.StatusUnprocessableEntity, "meeting_package_is_free", "Use the free acquisition action for this meeting package.")
	case errors.Is(err, ErrMeetingPackagePaid):
		writeError(writer, http.StatusUnprocessableEntity, "meeting_package_requires_payment", "Add this meeting package to the cart before checkout.")
	case errors.Is(err, ErrMeetingPackageOwner):
		writeError(writer, http.StatusUnprocessableEntity, "meeting_package_owner_purchase_invalid", "You cannot purchase your own meeting package.")
	case errors.Is(err, ErrMeetingPackageAlreadyOwned):
		writeError(writer, http.StatusConflict, "meeting_package_already_owned", "You already have active access to this meeting package.")
	case errors.Is(err, ErrMeetingPackageUnavailable):
		writeError(writer, http.StatusConflict, "meeting_package_purchase_closed", "This meeting package is no longer available for purchase.")
	case errors.Is(err, ErrMeetingBookingUnavailable):
		writeError(writer, http.StatusConflict, "meeting_booking_checkout_closed", "This meeting reservation is no longer available for checkout.")
	case errors.Is(err, ErrProductFree):
		writeError(writer, http.StatusUnprocessableEntity, "product_is_free", "Free products require a dedicated claim flow.")
	case errors.Is(err, ErrProductOwner):
		writeError(writer, http.StatusUnprocessableEntity, "product_owner_purchase_invalid", "You cannot purchase your own product.")
	case errors.Is(err, ErrProductAlreadyOwned):
		writeError(writer, http.StatusConflict, "product_already_owned", "You already have active access to this virtual product.")
	case errors.Is(err, ErrProductUnavailable):
		writeError(writer, http.StatusConflict, "product_purchase_closed", "This product is no longer available for purchase.")
	case errors.Is(err, ErrProductInventory):
		writeError(writer, http.StatusConflict, "product_inventory_insufficient", "The requested product quantity is no longer available.")
	case errors.Is(err, ErrProductQuantity):
		writeError(writer, http.StatusUnprocessableEntity, "product_quantity_invalid", "Quantity must be between 1 and 99.")
	case errors.Is(err, ErrEventOwner):
		writeError(writer, http.StatusUnprocessableEntity, "event_owner_purchase_invalid", "You cannot purchase a ticket for your own event.")
	case errors.Is(err, ErrEventUnavailable):
		writeError(writer, http.StatusConflict, "event_ticket_sales_closed", "Ticket sales are closed for this event.")
	case errors.Is(err, ErrEventCapacity):
		writeError(writer, http.StatusConflict, "event_ticket_capacity_reached", "The requested ticket quantity is no longer available.")
	case errors.Is(err, ErrEventPurchaseLimit):
		writeError(writer, http.StatusConflict, "event_ticket_purchase_limit", "This event's purchase limit would be exceeded.")
	case errors.Is(err, ErrEventQuantity):
		writeError(writer, http.StatusUnprocessableEntity, "event_ticket_quantity_invalid", "Quantity must be between 1 and 99.")
	case errors.Is(err, ErrEventOrganizer):
		writeError(writer, http.StatusForbidden, "event_organizer_required", "Only the event organizer or an administrator can manage attendance.")
	case errors.Is(err, ErrEventTicketToken):
		writeError(writer, http.StatusForbidden, "event_ticket_qr_invalid", "This ticket QR proof is invalid.")
	case errors.Is(err, ErrEventTicketState):
		writeError(writer, http.StatusConflict, "event_ticket_not_active", "This ticket is no longer valid for entry.")
	case errors.Is(err, ErrEventTicketChecked):
		writeError(writer, http.StatusConflict, "event_ticket_already_checked_in", "This ticket has already been checked in.")
	case errors.Is(err, ErrTicketProtection):
		writeError(writer, http.StatusServiceUnavailable, "event_ticket_qr_unavailable", "Secure ticket QR protection is not configured.")
	case errors.Is(err, ErrShippingAddress):
		writeError(writer, http.StatusUnprocessableEntity, "shipping_address_required", "A complete delivery address is required for physical products.")
	case errors.Is(err, ErrShippingProtection):
		writeError(writer, http.StatusServiceUnavailable, "shipping_protection_unavailable", "Secure delivery data storage is not configured.")
	case errors.Is(err, ErrCartLimit):
		writeError(writer, http.StatusConflict, "cart_limit_reached", "The cart cannot contain more than 50 items.")
	case errors.Is(err, ErrCheckoutEmpty):
		writeError(writer, http.StatusUnprocessableEntity, "cart_empty", "The cart is empty.")
	case errors.Is(err, ErrCheckoutCurrency):
		writeError(writer, http.StatusUnprocessableEntity, "cart_currency_empty", "The cart has no item in the requested currency.")
	case errors.Is(err, ErrIdempotencyConflict):
		writeError(writer, http.StatusConflict, "idempotency_conflict", "This Idempotency-Key was already used with another request.")
	case errors.Is(err, ErrPaymentUnavailable):
		writeError(writer, http.StatusConflict, "payment_method_unavailable", "This payment method is no longer available for the order currency.")
	case errors.Is(err, ErrPaymentState):
		writeError(writer, http.StatusConflict, "payment_state_conflict", "This order or payment has already moved to another state.")
	case errors.Is(err, ErrPaymentReference):
		writeError(writer, http.StatusConflict, "payment_reference_used", "This payment reference was already submitted.")
	case errors.Is(err, ErrRefundReference):
		writeError(writer, http.StatusConflict, "refund_reference_used", "This refund reference was already recorded.")
	case errors.Is(err, ErrCouponInvalid):
		writeError(writer, http.StatusUnprocessableEntity, "coupon_invalid", "This coupon code is invalid.")
	case errors.Is(err, ErrCouponExpired):
		writeError(writer, http.StatusUnprocessableEntity, "coupon_expired", "This coupon code is not currently active.")
	case errors.Is(err, ErrCouponExhausted):
		writeError(writer, http.StatusConflict, "coupon_exhausted", "This coupon code has reached its usage limit.")
	case errors.Is(err, ErrCouponIneligible):
		writeError(writer, http.StatusUnprocessableEntity, "coupon_ineligible", "This coupon code does not apply to the selected courses or account.")
	case errors.Is(err, ErrCouponMinimum):
		writeError(writer, http.StatusUnprocessableEntity, "coupon_minimum_order", "The cart does not reach this coupon code's minimum order.")
	case errors.Is(err, ErrCouponFirstPurchase):
		writeError(writer, http.StatusUnprocessableEntity, "coupon_first_purchase_only", "This coupon code is reserved for a first purchase.")
	case errors.Is(err, ErrCouponCodeConflict):
		writeError(writer, http.StatusConflict, "coupon_code_conflict", "This coupon code already exists.")
	case errors.Is(err, ErrCouponUsageLimit):
		writeError(writer, http.StatusConflict, "coupon_usage_limit_conflict", "The usage limit cannot be lower than current uses and reservations.")
	case errors.Is(err, ErrReconciliationReference):
		writeError(writer, http.StatusConflict, "reconciliation_reference_conflict", "This provider statement was already reconciled.")
	case errors.Is(err, ErrPayoutBalance):
		writeError(writer, http.StatusConflict, "payout_balance_insufficient", "The available seller balance is insufficient for this payout.")
	case errors.Is(err, ErrPayoutState):
		writeError(writer, http.StatusConflict, "payout_state_conflict", "This payout has already moved to another state.")
	case errors.Is(err, ErrPayoutReference):
		writeError(writer, http.StatusConflict, "payout_reference_used", "This provider payout reference was already recorded.")
	case errors.Is(err, ErrTaxRuleConflict):
		writeError(writer, http.StatusConflict, "tax_rule_conflict", "An active tax rule already covers this country, class and period.")
	case errors.Is(err, ErrTaxLocation):
		writeError(writer, http.StatusUnprocessableEntity, "tax_location_invalid", "The tax country is invalid or inconsistent with the shipping address.")
	case errors.Is(err, ErrTaxDocumentState):
		writeError(writer, http.StatusConflict, "tax_document_state", "A tax document cannot be issued for this order state.")
	default:
		handler.internalError(writer, request, "mutate cart", err)
	}
	return true
}

func normalizeShippingAddress(value *ShippingAddressInput) {
	value.Recipient = strings.TrimSpace(value.Recipient)
	value.Phone = strings.TrimSpace(value.Phone)
	value.AddressLine1 = strings.TrimSpace(value.AddressLine1)
	value.AddressLine2 = strings.TrimSpace(value.AddressLine2)
	value.City = strings.TrimSpace(value.City)
	value.Region = strings.TrimSpace(value.Region)
	value.PostalCode = strings.TrimSpace(value.PostalCode)
	value.CountryCode = strings.ToUpper(strings.TrimSpace(value.CountryCode))
}

func validShippingAddress(value ShippingAddressInput) bool {
	fields := []string{value.Recipient, value.Phone, value.AddressLine1, value.AddressLine2, value.City, value.Region, value.PostalCode, value.CountryCode}
	for _, field := range fields {
		if strings.ContainsAny(field, "\r\n\x00") {
			return false
		}
	}
	return runeRange(value.Recipient, 2, 160) && runeRange(value.Phone, 5, 32) && runeRange(value.AddressLine1, 3, 240) && runeRange(value.AddressLine2, 0, 240) && runeRange(value.City, 1, 120) && runeRange(value.Region, 0, 120) && runeRange(value.PostalCode, 0, 32) && regexp.MustCompile(`^[A-Z]{2}$`).MatchString(value.CountryCode)
}

func uniqueCommerceUUIDs(values []string) []string {
	if values == nil {
		return []string{}
	}
	seen, result := map[string]bool{}, make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if !uuidPattern.MatchString(value) || seen[value] {
			return nil
		}
		seen[value] = true
		result = append(result, value)
	}
	return result
}

func decodeCommerceJSON(writer http.ResponseWriter, request *http.Request, limit int64, destination any) bool {
	decoder := json.NewDecoder(io.LimitReader(request.Body, limit))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The request payload is invalid.")
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		writeError(writer, http.StatusUnprocessableEntity, "validation_failed", "The request payload must contain one JSON object.")
		return false
	}
	return true
}

func hasCommerceRole(principal identity.Principal, role string) bool {
	for _, value := range principal.Roles {
		if value == role {
			return true
		}
	}
	return false
}

func oneOfCommerce(value string, choices ...string) bool {
	for _, choice := range choices {
		if value == choice {
			return true
		}
	}
	return false
}

func runeRange(value string, minimum, maximum int) bool {
	size := utf8.RuneCountInString(value)
	return size >= minimum && size <= maximum
}

func safePrivatePaymentPath(value string) bool {
	if value == "" {
		return true
	}
	return len(value) <= 500 && strings.HasPrefix(value, "/private/offline-payments/") && !strings.Contains(value, "..") && !strings.ContainsAny(value, "\\\r\n\x00")
}

func safeCommerceAsset(value string) bool {
	if value == "" {
		return true
	}
	if strings.HasPrefix(value, "/") {
		return len(value) <= 500 && !strings.Contains(value, "..") && !strings.ContainsAny(value, "\\\r\n\x00")
	}
	parsed, err := url.ParseRequestURI(value)
	return err == nil && len(value) <= 500 && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Hostname() != "" && parsed.User == nil
}

func validPaymentDetails(details map[string]string) bool {
	if len(details) == 0 || len(details) > 20 {
		return false
	}
	for key, value := range details {
		if !runeRange(key, 1, 80) || !runeRange(value, 1, 500) || strings.ContainsAny(key+value, "\r\n\x00") {
			return false
		}
	}
	return true
}

func emptyBody(request *http.Request) bool {
	decoder := json.NewDecoder(io.LimitReader(request.Body, 1024))
	decoder.DisallowUnknownFields()
	var payload struct{}
	if err := decoder.Decode(&payload); err != nil {
		return false
	}
	var extra any
	return errors.Is(decoder.Decode(&extra), io.EOF)
}

func requestLocale(request *http.Request) string {
	if value := strings.TrimSpace(request.URL.Query().Get("locale")); value != "" {
		return value
	}
	return request.Header.Get("Accept-Language")
}

func (handler *Handler) internalError(writer http.ResponseWriter, request *http.Request, operation string, err error) {
	handler.logger.Error(operation, "error", err, "method", request.Method, "path", request.URL.Path)
	writeError(writer, http.StatusInternalServerError, "internal_error", "An unexpected error occurred.")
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
