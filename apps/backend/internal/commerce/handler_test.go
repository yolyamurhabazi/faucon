package commerce

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"lms.local/platform/internal/identity"
)

type authenticatorStub struct{ principal identity.Principal }

func (stub authenticatorStub) Authenticate(context.Context, string) (identity.Principal, string, error) {
	return stub.principal, "session-id", nil
}

func (stub authenticatorStub) AuthenticateMutation(context.Context, string, string) (identity.Principal, error) {
	return stub.principal, nil
}

type repositoryStub struct {
	operation string
	err       error
}

func (stub *repositoryStub) GetCart(context.Context, string, string) (Cart, error) {
	stub.operation = "get"
	return Cart{ItemCount: 1, Items: []CartItem{{PublicID: "20000000-0000-4000-8000-000000000001"}}}, stub.err
}

func (stub *repositoryStub) AddCourse(context.Context, string, string, string, string) (CartMutationResult, error) {
	stub.operation = "add"
	return CartMutationResult{Created: true, ItemPublicID: "20000000-0000-4000-8000-000000000001", Cart: Cart{ItemCount: 1}}, stub.err
}

func (stub *repositoryStub) AddProduct(context.Context, string, string, int, string, string) (CartMutationResult, error) {
	stub.operation = "add-product"
	return CartMutationResult{Created: true, ItemPublicID: "20000000-0000-4000-8000-000000000002", Cart: Cart{ItemCount: 1}}, stub.err
}

func (stub *repositoryStub) AddEventTicket(context.Context, string, string, int, string, string) (CartMutationResult, error) {
	stub.operation = "add_event_ticket"
	return CartMutationResult{Cart: Cart{Items: []CartItem{}, Totals: []CartTotal{}}, Created: true}, stub.err
}

func (stub *repositoryStub) AddBundle(context.Context, string, string, string, string) (CartMutationResult, error) {
	stub.operation = "add-bundle"
	return CartMutationResult{Created: true, ItemPublicID: "20000000-0000-4000-8000-000000000003", Cart: Cart{ItemCount: 1}}, stub.err
}

func (stub *repositoryStub) AddMeetingPackage(context.Context, string, string, string, string) (CartMutationResult, error) {
	stub.operation = "add-meeting-package"
	return CartMutationResult{Created: true, ItemPublicID: "20000000-0000-4000-8000-000000000004", Cart: Cart{ItemCount: 1}}, stub.err
}

func (stub *repositoryStub) AcquireMeetingPackage(context.Context, string, string, string, string) (MeetingPackageAcquisition, error) {
	stub.operation = "acquire-meeting-package"
	return MeetingPackageAcquisition{SalePublicID: "21000000-0000-4000-8000-000000000001", SessionsURL: "/panel/meetings/purchased-packages/21000000-0000-4000-8000-000000000001/sessions"}, stub.err
}

func (stub *repositoryStub) UpdateItemQuantity(context.Context, string, string, int, string, string) (CartMutationResult, error) {
	stub.operation = "quantity"
	return CartMutationResult{Updated: true, ItemPublicID: "20000000-0000-4000-8000-000000000002", Cart: Cart{ItemCount: 2}}, stub.err
}

func (stub *repositoryStub) RemoveItem(context.Context, string, string, string, string) (CartMutationResult, error) {
	stub.operation = "remove"
	return CartMutationResult{Removed: true, ItemPublicID: "20000000-0000-4000-8000-000000000001", Cart: Cart{}}, stub.err
}

func (stub *repositoryStub) CreateOrder(context.Context, string, string, CheckoutInput, string) (CheckoutResult, error) {
	stub.operation = "checkout"
	return CheckoutResult{Order: Order{PublicID: "40000000-0000-4000-8000-000000000001", Reference: "FT-AABBCCDDEEFF", Status: "pending_payment", Currency: "USD", Items: []OrderItem{}, PaymentMethods: []PaymentMethod{}, CheckoutPath: "/checkout/40000000-0000-4000-8000-000000000001"}}, stub.err
}

func (stub *repositoryStub) ValidateCoupon(context.Context, string, CheckoutInput, string) (CouponPreview, error) {
	stub.operation = "coupon"
	return CouponPreview{PublicID: "93000000-0000-4000-8000-000000000001", Code: "QA20", Currency: "USD", SubtotalMinor: 12500, DiscountMinor: 2500, TotalMinor: 10000, EligibleItemCount: 1}, stub.err
}

func (stub *repositoryStub) ListDiscountCodes(context.Context, DiscountCodeAdminQuery) (DiscountCodeAdminPage, error) {
	stub.operation = "discount-list"
	return DiscountCodeAdminPage{Items: []DiscountCodeAdmin{}, Page: 1, Pages: 1}, stub.err
}

func (stub *repositoryStub) CreateDiscountCode(context.Context, string, string, DiscountCodeAdminInput) (DiscountCodeAdmin, error) {
	stub.operation = "discount-create"
	return DiscountCodeAdmin{PublicID: "94000000-0000-4000-8000-000000000001", Code: "QA20", Status: "active"}, stub.err
}

func (stub *repositoryStub) UpdateDiscountCode(context.Context, string, string, string, DiscountCodeAdminInput) (DiscountCodeAdmin, error) {
	stub.operation = "discount-update"
	return DiscountCodeAdmin{PublicID: "94000000-0000-4000-8000-000000000001", Code: "QA20", Status: "inactive"}, stub.err
}

func (stub *repositoryStub) GetOrder(context.Context, string, string, string) (Order, error) {
	stub.operation = "order"
	return Order{PublicID: "40000000-0000-4000-8000-000000000001", Reference: "FT-AABBCCDDEEFF", Status: "pending_payment", Currency: "USD", Items: []OrderItem{}, PaymentMethods: []PaymentMethod{}}, stub.err
}

func (stub *repositoryStub) SubmitOfflinePayment(context.Context, string, string, string, OfflinePaymentSubmit, string) (Order, error) {
	stub.operation = "offline-submit"
	return Order{PublicID: "40000000-0000-4000-8000-000000000001", Status: "processing", OfflinePayment: &OfflinePaymentRequest{PublicID: "60000000-0000-4000-8000-000000000001", Status: "submitted"}}, stub.err
}

func (stub *repositoryStub) ListOfflinePaymentAccounts(context.Context, string) ([]OfflinePaymentAccount, error) {
	stub.operation = "offline-accounts"
	return []OfflinePaymentAccount{}, stub.err
}

func (stub *repositoryStub) CreateOfflinePaymentAccount(context.Context, string, string, OfflinePaymentAccountCreate) (OfflinePaymentAccount, error) {
	stub.operation = "offline-account-create"
	return OfflinePaymentAccount{PublicID: "70000000-0000-4000-8000-000000000001", Title: "Banque QA", Status: "active"}, stub.err
}

func (stub *repositoryStub) ListOfflinePayments(context.Context, OfflinePaymentQuery) (OfflinePaymentPage, error) {
	stub.operation = "offline-list"
	return OfflinePaymentPage{Items: []OfflinePaymentRequest{}, Page: 1, Pages: 1}, stub.err
}

func (stub *repositoryStub) ReviewOfflinePayment(context.Context, string, string, string, OfflinePaymentReview) (OfflinePaymentRequest, error) {
	stub.operation = "offline-review"
	return OfflinePaymentRequest{PublicID: "60000000-0000-4000-8000-000000000001", Status: "approved"}, stub.err
}

func (stub *repositoryStub) RefundOfflinePayment(context.Context, string, string, string, OfflineRefundCreate) (Refund, error) {
	stub.operation = "offline-refund"
	return Refund{PublicID: "90000000-0000-4000-8000-000000000001", PaymentID: "60000000-0000-4000-8000-000000000001", Status: "completed", AmountMinor: 12500, Currency: "USD"}, stub.err
}

func (stub *repositoryStub) ListPurchases(context.Context, PurchaseQuery) (PurchasePage, error) {
	stub.operation = "purchases"
	return PurchasePage{Items: []Purchase{{PublicID: "91000000-0000-4000-8000-000000000001", Status: "active", Currency: "USD", TotalMinor: 12500}}, Page: 1, Pages: 1, Total: 1}, stub.err
}

func (stub *repositoryStub) ListEventPasses(context.Context, EventPassQuery) (EventPassPage, error) {
	stub.operation = "event-passes"
	return EventPassPage{Items: []EventPass{{PublicID: "96000000-0000-4000-8000-000000000001", Status: "active", QRValue: "/panel/events/check-in?ticket=96000000-0000-4000-8000-000000000001&token=proof"}}, Page: 1, Pages: 1, Total: 1}, stub.err
}

func (stub *repositoryStub) GetEventPass(context.Context, string, string, string) (EventPass, error) {
	stub.operation = "event-pass"
	return EventPass{PublicID: "96000000-0000-4000-8000-000000000001", Status: "active", QRValue: "/panel/events/check-in?ticket=96000000-0000-4000-8000-000000000001&token=proof"}, stub.err
}

func (stub *repositoryStub) ListEventAttendees(context.Context, EventAttendeeQuery) (EventAttendeePage, error) {
	stub.operation = "event-attendees"
	return EventAttendeePage{EventID: "97000000-0000-4000-8000-000000000001", EventSlug: "qa-event", EventTitle: "QA Event", Items: []EventAttendee{}, Page: 1, Pages: 1}, stub.err
}

func (stub *repositoryStub) CheckInEventTicket(context.Context, EventCheckInCommand) (EventCheckInResult, error) {
	stub.operation = "event-check-in"
	return EventCheckInResult{EventID: "97000000-0000-4000-8000-000000000001", Ticket: EventAttendee{TicketPublicID: "96000000-0000-4000-8000-000000000001", Status: "active", CheckedIn: true}}, stub.err
}

func (stub *repositoryStub) ListProductFulfillments(context.Context, ProductFulfillmentQuery) (ProductFulfillmentPage, error) {
	stub.operation = "fulfillment-list"
	return ProductFulfillmentPage{Items: []ProductFulfillment{{PublicID: "95000000-0000-4000-8000-000000000001", Status: "pending"}}, Page: 1, Pages: 1, Total: 1}, stub.err
}

func (stub *repositoryStub) UpdateProductFulfillment(_ context.Context, _, _, _, status, _ string) (ProductFulfillment, error) {
	stub.operation = "fulfillment-update"
	return ProductFulfillment{PublicID: "95000000-0000-4000-8000-000000000001", Status: status}, stub.err
}

func (stub *repositoryStub) ListFinancialTransactions(context.Context, FinancialTransactionQuery) (FinancialTransactionPage, error) {
	stub.operation = "financial-transactions"
	return FinancialTransactionPage{Items: []FinancialTransaction{{PublicID: "92000000-0000-4000-8000-000000000001", Status: "posted", Currency: "USD", AmountMinor: 12500, Entries: []LedgerEntry{}}}, Page: 1, Pages: 1, Total: 1}, stub.err
}

func (stub *repositoryStub) CreatePaymentReconciliation(context.Context, string, string, PaymentReconciliationInput) (PaymentReconciliation, error) {
	stub.operation = "reconciliation-create"
	return PaymentReconciliation{PublicID: "99000000-0000-4000-8000-000000000001", Provider: "qa_hosted", Status: "balanced", Lines: []PaymentReconciliationLine{}}, stub.err
}

func (stub *repositoryStub) ListPaymentReconciliations(context.Context, PaymentReconciliationQuery) (PaymentReconciliationPage, error) {
	stub.operation = "reconciliation-list"
	return PaymentReconciliationPage{Items: []PaymentReconciliation{}, Page: 1, Pages: 1}, stub.err
}

func (stub *repositoryStub) GetPaymentReconciliation(context.Context, string) (PaymentReconciliation, error) {
	stub.operation = "reconciliation-get"
	return PaymentReconciliation{PublicID: "99000000-0000-4000-8000-000000000001", Provider: "qa_hosted", Status: "balanced", Lines: []PaymentReconciliationLine{}}, stub.err
}

func (stub *repositoryStub) GetPayoutSummary(context.Context, string, string) (PayoutSummary, error) {
	stub.operation = "payout-summary"
	return PayoutSummary{Currency: "USD", LedgerBalanceMinor: 12500, AvailableMinor: 12500}, stub.err
}

func (stub *repositoryStub) CreatePayout(context.Context, string, string, PayoutRequestInput) (Payout, error) {
	stub.operation = "payout-create"
	return Payout{PublicID: "99100000-0000-4000-8000-000000000001", Status: "requested", Currency: "USD", AmountMinor: 2500}, stub.err
}

func (stub *repositoryStub) ListPayouts(context.Context, PayoutQuery) (PayoutPage, error) {
	stub.operation = "payout-list"
	return PayoutPage{Items: []Payout{{PublicID: "99100000-0000-4000-8000-000000000001", Status: "requested", Currency: "USD", AmountMinor: 2500}}, Page: 1, Pages: 1, Total: 1}, stub.err
}

func (stub *repositoryStub) ReviewPayout(_ context.Context, _, _, _ string, decision PayoutDecision) (Payout, error) {
	stub.operation = "payout-" + decision.Action
	return Payout{PublicID: "99100000-0000-4000-8000-000000000001", Status: map[string]string{"complete": "completed", "reject": "rejected"}[decision.Action], Currency: "USD", AmountMinor: 2500}, stub.err
}

func (stub *repositoryStub) ListTaxRules(context.Context, TaxRuleQuery) (TaxRulePage, error) {
	stub.operation = "tax-rule-list"
	return TaxRulePage{Items: []TaxRule{{PublicID: "99200000-0000-4000-8000-000000000001", CountryCode: "ZA", TaxClass: "course", Status: "active", RateBasisPoints: 1500}}, Page: 1, Pages: 1, Total: 1}, stub.err
}

func (stub *repositoryStub) CreateTaxRule(context.Context, string, string, TaxRuleInput) (TaxRule, error) {
	stub.operation = "tax-rule-create"
	return TaxRule{PublicID: "99200000-0000-4000-8000-000000000001", CountryCode: "ZA", TaxClass: "course", Status: "active", RateBasisPoints: 1500}, stub.err
}

func (stub *repositoryStub) UpdateTaxRule(context.Context, string, string, string, TaxRuleInput) (TaxRule, error) {
	stub.operation = "tax-rule-update"
	return TaxRule{PublicID: "99200000-0000-4000-8000-000000000001", CountryCode: "ZA", TaxClass: "course", Status: "inactive", RateBasisPoints: 1500}, stub.err
}

func (stub *repositoryStub) GetTaxDocuments(context.Context, string, string) ([]TaxDocument, error) {
	stub.operation = "tax-documents"
	return []TaxDocument{{PublicID: "99300000-0000-4000-8000-000000000001", DocumentNumber: "RCT-2026-00000001", DocumentType: "receipt", Status: "issued", Currency: "USD", TotalMinor: 1000, Lines: []TaxDocumentLine{}}}, stub.err
}

func (stub *repositoryStub) GetTaxSummary(context.Context, string, string, string) (TaxSummary, error) {
	stub.operation = "tax-summary"
	return TaxSummary{Currency: "USD", ReceiptCount: 1, NetTaxMinor: 150}, stub.err
}

func newTestMux(repository Repository, principal identity.Principal) *http.ServeMux {
	auth := identity.NewMiddleware(authenticatorStub{principal: principal}, "session", "csrf")
	handler := NewHandler(repository, auth, slog.New(slog.NewTextHandler(io.Discard, nil)))
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)
	return mux
}

func mutationRequest(method, target, body, key string) *http.Request {
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "proof"})
	request.Header.Set("X-CSRF-Token", "proof")
	request.Header.Set("Idempotency-Key", key)
	request.Header.Set("Content-Type", "application/json")
	return request
}

func TestCartRoutesRequireVerifiedSessionAndStrictMutation(t *testing.T) {
	repository := &repositoryStub{}
	mux := newTestMux(repository, identity.Principal{ID: "10000000-0000-4000-8000-000000000001", Verified: true})

	get := httptest.NewRequest(http.MethodGet, "/api/v3/me/cart", nil)
	get.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	getResponse := httptest.NewRecorder()
	mux.ServeHTTP(getResponse, get)
	if getResponse.Code != http.StatusOK || repository.operation != "get" || !strings.Contains(getResponse.Body.String(), `"item_count":1`) {
		t.Fatalf("cart response = %d %s", getResponse.Code, getResponse.Body.String())
	}

	withoutCSRF := httptest.NewRequest(http.MethodPost, "/api/v3/cart/courses/paid-course", strings.NewReader(`{}`))
	withoutCSRF.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	failed := httptest.NewRecorder()
	mux.ServeHTTP(failed, withoutCSRF)
	if failed.Code != http.StatusForbidden {
		t.Fatalf("expected CSRF refusal, got %d %s", failed.Code, failed.Body.String())
	}

	unknown := mutationRequest(http.MethodPost, "/api/v3/cart/courses/paid-course", `{"price_minor":1}`, "30000000-0000-4000-8000-000000000001")
	unknownResponse := httptest.NewRecorder()
	mux.ServeHTTP(unknownResponse, unknown)
	if unknownResponse.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected strict body refusal, got %d %s", unknownResponse.Code, unknownResponse.Body.String())
	}

	add := mutationRequest(http.MethodPost, "/api/v3/cart/courses/paid-course", `{}`, "30000000-0000-4000-8000-000000000002")
	addResponse := httptest.NewRecorder()
	mux.ServeHTTP(addResponse, add)
	if addResponse.Code != http.StatusCreated || repository.operation != "add" || !strings.Contains(addResponse.Body.String(), `"created":true`) {
		t.Fatalf("add response = %d %s", addResponse.Code, addResponse.Body.String())
	}

	remove := mutationRequest(http.MethodDelete, "/api/v3/cart/items/20000000-0000-4000-8000-000000000001", `{}`, "30000000-0000-4000-8000-000000000003")
	removeResponse := httptest.NewRecorder()
	mux.ServeHTTP(removeResponse, remove)
	if removeResponse.Code != http.StatusOK || repository.operation != "remove" || !strings.Contains(removeResponse.Body.String(), `"removed":true`) {
		t.Fatalf("remove response = %d %s", removeResponse.Code, removeResponse.Body.String())
	}
}

func TestProductCartRoutesValidateQuantityAndRemainIdempotent(t *testing.T) {
	repository := &repositoryStub{}
	mux := newTestMux(repository, identity.Principal{ID: "10000000-0000-4000-8000-000000000001", Verified: true})

	invalid := mutationRequest(http.MethodPost, "/api/v3/cart/products/product-demo", `{"quantity":0}`, "30000000-0000-4000-8000-000000000031")
	invalidRecorder := httptest.NewRecorder()
	mux.ServeHTTP(invalidRecorder, invalid)
	if invalidRecorder.Code != http.StatusUnprocessableEntity || repository.operation != "" {
		t.Fatalf("invalid quantity status=%d operation=%s", invalidRecorder.Code, repository.operation)
	}

	add := mutationRequest(http.MethodPost, "/api/v3/cart/products/product-demo", `{"quantity":2}`, "30000000-0000-4000-8000-000000000032")
	addRecorder := httptest.NewRecorder()
	mux.ServeHTTP(addRecorder, add)
	if addRecorder.Code != http.StatusCreated || repository.operation != "add-product" {
		t.Fatalf("product add status=%d operation=%s body=%s", addRecorder.Code, repository.operation, addRecorder.Body.String())
	}

	quantity := mutationRequest(http.MethodPatch, "/api/v3/cart/items/20000000-0000-4000-8000-000000000002", `{"quantity":3}`, "30000000-0000-4000-8000-000000000033")
	quantityRecorder := httptest.NewRecorder()
	mux.ServeHTTP(quantityRecorder, quantity)
	if quantityRecorder.Code != http.StatusOK || repository.operation != "quantity" {
		t.Fatalf("quantity status=%d operation=%s body=%s", quantityRecorder.Code, repository.operation, quantityRecorder.Body.String())
	}
}

func TestEventPassRoutesRequireOwnershipAndStrictCheckInProof(t *testing.T) {
	repository := &repositoryStub{}
	mux := newTestMux(repository, identity.Principal{ID: "10000000-0000-4000-8000-000000000001", Verified: true})

	passes := httptest.NewRequest(http.MethodGet, "/api/v3/me/event-tickets?status=active", nil)
	passes.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	passesResponse := httptest.NewRecorder()
	mux.ServeHTTP(passesResponse, passes)
	if passesResponse.Code != http.StatusOK || repository.operation != "event-passes" || !strings.Contains(passesResponse.Body.String(), `"public_id":"96000000-0000-4000-8000-000000000001"`) {
		t.Fatalf("event pass response = %d %s", passesResponse.Code, passesResponse.Body.String())
	}

	invalid := mutationRequest(http.MethodPost, "/api/v3/me/events/qa-event/check-ins", `{"ticket_public_id":"96000000-0000-4000-8000-000000000001","token":"invalid"}`, "98000000-0000-4000-8000-000000000001")
	invalidResponse := httptest.NewRecorder()
	mux.ServeHTTP(invalidResponse, invalid)
	if invalidResponse.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected strict QR validation, got %d %s", invalidResponse.Code, invalidResponse.Body.String())
	}

	valid := mutationRequest(http.MethodPost, "/api/v3/me/events/qa-event/check-ins", `{"ticket_public_id":"96000000-0000-4000-8000-000000000001","token":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}`, "98000000-0000-4000-8000-000000000002")
	validResponse := httptest.NewRecorder()
	mux.ServeHTTP(validResponse, valid)
	if validResponse.Code != http.StatusOK || repository.operation != "event-check-in" || !strings.Contains(validResponse.Body.String(), `"checked_in":true`) {
		t.Fatalf("event check-in response = %d %s", validResponse.Code, validResponse.Body.String())
	}
}

func TestEventTicketCartRouteRequiresPublicIDAndValidatedQuantity(t *testing.T) {
	repository := &repositoryStub{}
	mux := newTestMux(repository, identity.Principal{ID: "10000000-0000-4000-8000-000000000001", Verified: true})

	invalidIdentifier := mutationRequest(http.MethodPost, "/api/v3/cart/event-tickets/not-a-public-id", `{"quantity":1}`, "30000000-0000-4000-8000-000000000034")
	invalidIdentifierRecorder := httptest.NewRecorder()
	mux.ServeHTTP(invalidIdentifierRecorder, invalidIdentifier)
	if invalidIdentifierRecorder.Code != http.StatusUnprocessableEntity || repository.operation != "" {
		t.Fatalf("invalid ticket identifier status=%d operation=%s", invalidIdentifierRecorder.Code, repository.operation)
	}

	unsafe := mutationRequest(http.MethodPost, "/api/v3/cart/event-tickets/26000000-0000-4000-8000-000000000001", `{"quantity":2,"price_minor":1}`, "30000000-0000-4000-8000-000000000035")
	unsafeRecorder := httptest.NewRecorder()
	mux.ServeHTTP(unsafeRecorder, unsafe)
	if unsafeRecorder.Code != http.StatusUnprocessableEntity || repository.operation != "" {
		t.Fatalf("unsafe ticket payload status=%d operation=%s", unsafeRecorder.Code, repository.operation)
	}

	invalidQuantity := mutationRequest(http.MethodPost, "/api/v3/cart/event-tickets/26000000-0000-4000-8000-000000000001", `{"quantity":100}`, "30000000-0000-4000-8000-000000000036")
	invalidQuantityRecorder := httptest.NewRecorder()
	mux.ServeHTTP(invalidQuantityRecorder, invalidQuantity)
	if invalidQuantityRecorder.Code != http.StatusUnprocessableEntity || repository.operation != "" {
		t.Fatalf("invalid ticket quantity status=%d operation=%s", invalidQuantityRecorder.Code, repository.operation)
	}

	add := mutationRequest(http.MethodPost, "/api/v3/cart/event-tickets/26000000-0000-4000-8000-000000000001", `{"quantity":2}`, "30000000-0000-4000-8000-000000000037")
	addRecorder := httptest.NewRecorder()
	mux.ServeHTTP(addRecorder, add)
	if addRecorder.Code != http.StatusCreated || repository.operation != "add_event_ticket" || !strings.Contains(addRecorder.Body.String(), `"created":true`) {
		t.Fatalf("ticket add status=%d operation=%s body=%s", addRecorder.Code, repository.operation, addRecorder.Body.String())
	}
}

func TestBundleCartRouteIsStrictProtectedAndUsesServerState(t *testing.T) {
	repository := &repositoryStub{}
	mux := newTestMux(repository, identity.Principal{ID: "10000000-0000-4000-8000-000000000001", Verified: true})

	unsafe := mutationRequest(http.MethodPost, "/api/v3/cart/bundles/pack-carriere", `{"price_minor":1}`, "30000000-0000-4000-8000-000000000041")
	unsafeRecorder := httptest.NewRecorder()
	mux.ServeHTTP(unsafeRecorder, unsafe)
	if unsafeRecorder.Code != http.StatusUnprocessableEntity || repository.operation != "" {
		t.Fatalf("unsafe bundle payload status=%d operation=%s", unsafeRecorder.Code, repository.operation)
	}

	add := mutationRequest(http.MethodPost, "/api/v3/cart/bundles/pack-carriere", `{}`, "30000000-0000-4000-8000-000000000042")
	addRecorder := httptest.NewRecorder()
	mux.ServeHTTP(addRecorder, add)
	if addRecorder.Code != http.StatusCreated || repository.operation != "add-bundle" || !strings.Contains(addRecorder.Body.String(), `"created":true`) {
		t.Fatalf("bundle add status=%d operation=%s body=%s", addRecorder.Code, repository.operation, addRecorder.Body.String())
	}

	repository.err = ErrBundleAlreadyOwned
	owned := mutationRequest(http.MethodPost, "/api/v3/cart/bundles/pack-carriere", `{}`, "30000000-0000-4000-8000-000000000043")
	ownedRecorder := httptest.NewRecorder()
	mux.ServeHTTP(ownedRecorder, owned)
	if ownedRecorder.Code != http.StatusConflict || !strings.Contains(ownedRecorder.Body.String(), `"bundle_already_owned"`) {
		t.Fatalf("owned bundle status=%d body=%s", ownedRecorder.Code, ownedRecorder.Body.String())
	}
}

func TestCouponPreviewIsCSRFProtectedStrictAndServerCalculated(t *testing.T) {
	repository := &repositoryStub{}
	mux := newTestMux(repository, identity.Principal{ID: "10000000-0000-4000-8000-000000000001", Verified: true})

	withoutCSRF := httptest.NewRequest(http.MethodPost, "/api/v3/cart/coupons/validate", strings.NewReader(`{"currency":"USD","coupon_code":"QA20"}`))
	withoutCSRF.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	withoutCSRFResponse := httptest.NewRecorder()
	mux.ServeHTTP(withoutCSRFResponse, withoutCSRF)
	if withoutCSRFResponse.Code != http.StatusForbidden {
		t.Fatalf("coupon preview without CSRF = %d %s", withoutCSRFResponse.Code, withoutCSRFResponse.Body.String())
	}

	invalid := mutationRequest(http.MethodPost, "/api/v3/cart/coupons/validate", `{"currency":"USD","coupon_code":"x","discount_minor":9999}`, "30000000-0000-4000-8000-000000000011")
	invalidResponse := httptest.NewRecorder()
	mux.ServeHTTP(invalidResponse, invalid)
	if invalidResponse.Code != http.StatusUnprocessableEntity || repository.operation != "" {
		t.Fatalf("unsafe coupon payload accepted: %d %s", invalidResponse.Code, invalidResponse.Body.String())
	}

	valid := mutationRequest(http.MethodPost, "/api/v3/cart/coupons/validate", `{"currency":"usd","coupon_code":"QA20"}`, "30000000-0000-4000-8000-000000000012")
	validResponse := httptest.NewRecorder()
	mux.ServeHTTP(validResponse, valid)
	if validResponse.Code != http.StatusOK || repository.operation != "coupon" || !strings.Contains(validResponse.Body.String(), `"discount_minor":2500`) {
		t.Fatalf("coupon preview = %d %s", validResponse.Code, validResponse.Body.String())
	}

	repository.err = ErrCouponExpired
	expired := mutationRequest(http.MethodPost, "/api/v3/cart/coupons/validate", `{"currency":"USD","coupon_code":"QA20"}`, "30000000-0000-4000-8000-000000000013")
	expiredResponse := httptest.NewRecorder()
	mux.ServeHTTP(expiredResponse, expired)
	if expiredResponse.Code != http.StatusUnprocessableEntity || !strings.Contains(expiredResponse.Body.String(), `"coupon_expired"`) {
		t.Fatalf("expired coupon response = %d %s", expiredResponse.Code, expiredResponse.Body.String())
	}
}

func TestCartHandlerMapsBusinessErrorsWithoutLeakingInternals(t *testing.T) {
	repository := &repositoryStub{}
	mux := newTestMux(repository, identity.Principal{ID: "10000000-0000-4000-8000-000000000001", Verified: true})
	cases := []struct {
		err    error
		status int
	}{
		{ErrNotFound, http.StatusNotFound},
		{ErrCourseFree, http.StatusUnprocessableEntity},
		{ErrCourseOwner, http.StatusUnprocessableEntity},
		{ErrCourseAlreadyOwned, http.StatusConflict},
		{ErrCourseCapacity, http.StatusConflict},
		{ErrCoursePrerequisite, http.StatusConflict},
		{ErrIdempotencyConflict, http.StatusConflict},
	}
	for index, item := range cases {
		repository.err = item.err
		key := "30000000-0000-4000-8000-00000000000" + string(rune('1'+index))
		request := mutationRequest(http.MethodPost, "/api/v3/cart/courses/paid-course", `{}`, key)
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		if response.Code != item.status {
			t.Fatalf("expected %d for %v, got %d %s", item.status, item.err, response.Code, response.Body.String())
		}
	}
	repository.err = errors.New("database connection secret")
	request := mutationRequest(http.MethodPost, "/api/v3/cart/courses/paid-course", `{}`, "30000000-0000-4000-8000-000000000009")
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusInternalServerError || strings.Contains(response.Body.String(), "database connection secret") {
		t.Fatalf("internal details leaked: %d %s", response.Code, response.Body.String())
	}
}

func TestCheckoutCreatesServerOrderAndExposesOwnedOrder(t *testing.T) {
	repository := &repositoryStub{}
	mux := newTestMux(repository, identity.Principal{ID: "10000000-0000-4000-8000-000000000001", Verified: true})

	invalid := mutationRequest(http.MethodPost, "/api/v3/checkout/orders", `{"currency":"USD","total":1}`, "50000000-0000-4000-8000-000000000001")
	invalidResponse := httptest.NewRecorder()
	mux.ServeHTTP(invalidResponse, invalid)
	if invalidResponse.Code != http.StatusUnprocessableEntity || repository.operation != "" {
		t.Fatalf("checkout accepted browser total: %d %s", invalidResponse.Code, invalidResponse.Body.String())
	}

	checkout := mutationRequest(http.MethodPost, "/api/v3/checkout/orders", `{"currency":"usd"}`, "50000000-0000-4000-8000-000000000002")
	checkoutResponse := httptest.NewRecorder()
	mux.ServeHTTP(checkoutResponse, checkout)
	if checkoutResponse.Code != http.StatusCreated || repository.operation != "checkout" || !strings.Contains(checkoutResponse.Body.String(), `"reference":"FT-AABBCCDDEEFF"`) {
		t.Fatalf("checkout response = %d %s", checkoutResponse.Code, checkoutResponse.Body.String())
	}

	order := httptest.NewRequest(http.MethodGet, "/api/v3/me/orders/40000000-0000-4000-8000-000000000001", nil)
	order.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	orderResponse := httptest.NewRecorder()
	mux.ServeHTTP(orderResponse, order)
	if orderResponse.Code != http.StatusOK || repository.operation != "order" || !strings.Contains(orderResponse.Body.String(), `"can_pay":false`) {
		t.Fatalf("order response = %d %s", orderResponse.Code, orderResponse.Body.String())
	}
}

func TestOfflinePaymentSubmissionIsStrictAndCSRFProtected(t *testing.T) {
	repository := &repositoryStub{}
	mux := newTestMux(repository, identity.Principal{ID: "10000000-0000-4000-8000-000000000001", Verified: true})
	target := "/api/v3/orders/40000000-0000-4000-8000-000000000001/offline-payment"

	withoutCSRF := httptest.NewRequest(http.MethodPost, target, strings.NewReader(`{}`))
	withoutCSRF.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	failed := httptest.NewRecorder()
	mux.ServeHTTP(failed, withoutCSRF)
	if failed.Code != http.StatusForbidden {
		t.Fatalf("expected CSRF refusal, got %d %s", failed.Code, failed.Body.String())
	}

	paidAt := time.Now().UTC().Format(time.RFC3339)
	unsafe := mutationRequest(http.MethodPost, target, `{"payment_account_id":"70000000-0000-4000-8000-000000000001","reference_number":"TX-QA","paid_at":"`+paidAt+`","attachment_path":"/private/offline-payments/../secret"}`, "80000000-0000-4000-8000-000000000001")
	unsafeResponse := httptest.NewRecorder()
	mux.ServeHTTP(unsafeResponse, unsafe)
	if unsafeResponse.Code != http.StatusUnprocessableEntity || repository.operation != "" {
		t.Fatalf("unsafe evidence accepted: %d %s", unsafeResponse.Code, unsafeResponse.Body.String())
	}

	valid := mutationRequest(http.MethodPost, target, `{"payment_account_id":"70000000-0000-4000-8000-000000000001","reference_number":"TX-QA","paid_at":"`+paidAt+`"}`, "80000000-0000-4000-8000-000000000002")
	validResponse := httptest.NewRecorder()
	mux.ServeHTTP(validResponse, valid)
	if validResponse.Code != http.StatusCreated || repository.operation != "offline-submit" || !strings.Contains(validResponse.Body.String(), `"status":"processing"`) {
		t.Fatalf("offline submit response = %d %s", validResponse.Code, validResponse.Body.String())
	}
}

func TestFinancialReportingScopesPurchasesAndRequiresAdministration(t *testing.T) {
	accountID := "10000000-0000-4000-8000-000000000001"
	repository := &repositoryStub{}
	account := newTestMux(repository, identity.Principal{ID: accountID, Verified: true})

	purchases := httptest.NewRequest(http.MethodGet, "/api/v3/me/purchases?status=active&page=1", nil)
	purchases.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	purchasesResponse := httptest.NewRecorder()
	account.ServeHTTP(purchasesResponse, purchases)
	if purchasesResponse.Code != http.StatusOK || repository.operation != "purchases" || !strings.Contains(purchasesResponse.Body.String(), `"total":1`) {
		t.Fatalf("purchase history response = %d %s", purchasesResponse.Code, purchasesResponse.Body.String())
	}

	repository.operation = ""
	invalidPurchases := httptest.NewRequest(http.MethodGet, "/api/v3/me/purchases?status=hidden", nil)
	invalidPurchases.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	invalidPurchasesResponse := httptest.NewRecorder()
	account.ServeHTTP(invalidPurchasesResponse, invalidPurchases)
	if invalidPurchasesResponse.Code != http.StatusUnprocessableEntity || repository.operation != "" {
		t.Fatalf("invalid purchase filter accepted: %d %s", invalidPurchasesResponse.Code, invalidPurchasesResponse.Body.String())
	}

	forbiddenJournal := httptest.NewRequest(http.MethodGet, "/api/v3/admin/financial/transactions", nil)
	forbiddenJournal.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	forbiddenJournalResponse := httptest.NewRecorder()
	account.ServeHTTP(forbiddenJournalResponse, forbiddenJournal)
	if forbiddenJournalResponse.Code != http.StatusForbidden {
		t.Fatalf("non-admin accessed financial journal: %d %s", forbiddenJournalResponse.Code, forbiddenJournalResponse.Body.String())
	}

	adminRepository := &repositoryStub{}
	admin := newTestMux(adminRepository, identity.Principal{ID: "10000000-0000-4000-8000-000000000002", Verified: true, Roles: []string{"admin"}})
	journal := httptest.NewRequest(http.MethodGet, "/api/v3/admin/financial/transactions?currency=usd&event_type=payment_captured&page=1", nil)
	journal.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	journalResponse := httptest.NewRecorder()
	admin.ServeHTTP(journalResponse, journal)
	if journalResponse.Code != http.StatusOK || adminRepository.operation != "financial-transactions" || !strings.Contains(journalResponse.Body.String(), `"status":"posted"`) {
		t.Fatalf("financial journal response = %d %s", journalResponse.Code, journalResponse.Body.String())
	}
	payoutJournal := httptest.NewRequest(http.MethodGet, "/api/v3/admin/financial/transactions?currency=usd&event_type=payout_completed&page=1", nil)
	payoutJournal.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	payoutJournalResponse := httptest.NewRecorder()
	admin.ServeHTTP(payoutJournalResponse, payoutJournal)
	if payoutJournalResponse.Code != http.StatusOK || adminRepository.operation != "financial-transactions" {
		t.Fatalf("payout journal response = %d %s", payoutJournalResponse.Code, payoutJournalResponse.Body.String())
	}

	adminRepository.operation = ""
	invalidJournal := httptest.NewRequest(http.MethodGet, "/api/v3/admin/financial/transactions?currency=EURO", nil)
	invalidJournal.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	invalidJournalResponse := httptest.NewRecorder()
	admin.ServeHTTP(invalidJournalResponse, invalidJournal)
	if invalidJournalResponse.Code != http.StatusUnprocessableEntity || adminRepository.operation != "" {
		t.Fatalf("invalid journal filter accepted: %d %s", invalidJournalResponse.Code, invalidJournalResponse.Body.String())
	}
}

func TestPaymentReconciliationAdministrationIsStrictProtectedAndNonMutating(t *testing.T) {
	nonAdminRepository := &repositoryStub{}
	nonAdmin := newTestMux(nonAdminRepository, identity.Principal{ID: "10000000-0000-4000-8000-000000000001", Verified: true, Permissions: []string{"admin_sales_list"}})
	forbiddenRequest := httptest.NewRequest(http.MethodGet, "/api/v3/admin/payment-reconciliations", nil)
	forbiddenRequest.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	forbidden := httptest.NewRecorder()
	nonAdmin.ServeHTTP(forbidden, forbiddenRequest)
	if forbidden.Code != http.StatusForbidden || nonAdminRepository.operation != "" {
		t.Fatalf("non-admin accessed reconciliations: %d %s", forbidden.Code, forbidden.Body.String())
	}

	repository := &repositoryStub{}
	admin := newTestMux(repository, identity.Principal{ID: "10000000-0000-4000-8000-000000000002", Verified: true, Roles: []string{"admin"}})
	listed := httptest.NewRequest(http.MethodGet, "/api/v3/admin/payment-reconciliations?provider=qa_hosted&status=balanced&page=1", nil)
	listed.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	listedResponse := httptest.NewRecorder()
	admin.ServeHTTP(listedResponse, listed)
	if listedResponse.Code != http.StatusOK || repository.operation != "reconciliation-list" {
		t.Fatalf("reconciliation list response = %d %s", listedResponse.Code, listedResponse.Body.String())
	}

	repository.operation = ""
	invalidFilter := httptest.NewRequest(http.MethodGet, "/api/v3/admin/payment-reconciliations?provider=Unsafe%20Provider", nil)
	invalidFilter.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	invalidFilterResponse := httptest.NewRecorder()
	admin.ServeHTTP(invalidFilterResponse, invalidFilter)
	if invalidFilterResponse.Code != http.StatusUnprocessableEntity || repository.operation != "" {
		t.Fatalf("invalid reconciliation filter accepted: %d %s", invalidFilterResponse.Code, invalidFilterResponse.Body.String())
	}

	start, end := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339), time.Now().UTC().Format(time.RFC3339)
	body := `{"provider":"qa_hosted","statement_reference":"statement-001","period_start":"` + start + `","period_end":"` + end + `","currency":"usd","records":[{"provider_reference":"pay-001","status":"captured","amount_minor":12500,"currency":"usd"}]}`
	withoutCSRF := httptest.NewRequest(http.MethodPost, "/api/v3/admin/payment-reconciliations", strings.NewReader(body))
	withoutCSRF.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	withoutCSRFResponse := httptest.NewRecorder()
	admin.ServeHTTP(withoutCSRFResponse, withoutCSRF)
	if withoutCSRFResponse.Code != http.StatusForbidden {
		t.Fatalf("reconciliation mutation bypassed CSRF: %d %s", withoutCSRFResponse.Code, withoutCSRFResponse.Body.String())
	}

	repository.operation = ""
	strict := mutationRequest(http.MethodPost, "/api/v3/admin/payment-reconciliations", strings.TrimSuffix(body, "}")+`,"capture":true}`, "99000000-0000-4000-8000-000000000002")
	strictResponse := httptest.NewRecorder()
	admin.ServeHTTP(strictResponse, strict)
	if strictResponse.Code != http.StatusUnprocessableEntity || repository.operation != "" {
		t.Fatalf("unsafe reconciliation field accepted: %d %s", strictResponse.Code, strictResponse.Body.String())
	}

	created := mutationRequest(http.MethodPost, "/api/v3/admin/payment-reconciliations", body, "99000000-0000-4000-8000-000000000003")
	createdResponse := httptest.NewRecorder()
	admin.ServeHTTP(createdResponse, created)
	if createdResponse.Code != http.StatusCreated || repository.operation != "reconciliation-create" || !strings.Contains(createdResponse.Body.String(), `"status":"balanced"`) {
		t.Fatalf("reconciliation creation response = %d %s", createdResponse.Code, createdResponse.Body.String())
	}

	detail := httptest.NewRequest(http.MethodGet, "/api/v3/admin/payment-reconciliations/99000000-0000-4000-8000-000000000001", nil)
	detail.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	detailResponse := httptest.NewRecorder()
	admin.ServeHTTP(detailResponse, detail)
	if detailResponse.Code != http.StatusOK || repository.operation != "reconciliation-get" || !strings.Contains(detailResponse.Body.String(), `"provider":"qa_hosted"`) {
		t.Fatalf("reconciliation detail response = %d %s", detailResponse.Code, detailResponse.Body.String())
	}
}

func TestPayoutRoutesArePermissionedStrictAndCSRFProtected(t *testing.T) {
	sellerRepository := &repositoryStub{}
	seller := newTestMux(sellerRepository, identity.Principal{ID: "10000000-0000-4000-8000-000000000001", Verified: true, Permissions: []string{"panel_financial_payout"}})

	summary := httptest.NewRequest(http.MethodGet, "/api/v3/me/payouts/summary?currency=usd", nil)
	summary.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	summaryResponse := httptest.NewRecorder()
	seller.ServeHTTP(summaryResponse, summary)
	if summaryResponse.Code != http.StatusOK || sellerRepository.operation != "payout-summary" || !strings.Contains(summaryResponse.Body.String(), `"available_minor":12500`) {
		t.Fatalf("payout summary response = %d %s", summaryResponse.Code, summaryResponse.Body.String())
	}

	listed := httptest.NewRequest(http.MethodGet, "/api/v3/me/payouts?status=requested&currency=usd&page=1", nil)
	listed.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	listedResponse := httptest.NewRecorder()
	seller.ServeHTTP(listedResponse, listed)
	if listedResponse.Code != http.StatusOK || sellerRepository.operation != "payout-list" || !strings.Contains(listedResponse.Body.String(), `"total":1`) {
		t.Fatalf("payout list response = %d %s", listedResponse.Code, listedResponse.Body.String())
	}

	withoutCSRF := httptest.NewRequest(http.MethodPost, "/api/v3/me/payouts", strings.NewReader(`{"amount_minor":2500,"currency":"usd","destination_label":"Compte vérifié"}`))
	withoutCSRF.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	withoutCSRFResponse := httptest.NewRecorder()
	seller.ServeHTTP(withoutCSRFResponse, withoutCSRF)
	if withoutCSRFResponse.Code != http.StatusForbidden {
		t.Fatalf("payout request bypassed CSRF: %d %s", withoutCSRFResponse.Code, withoutCSRFResponse.Body.String())
	}

	sellerRepository.operation = ""
	strict := mutationRequest(http.MethodPost, "/api/v3/me/payouts", `{"amount_minor":2500,"currency":"usd","destination_label":"Compte vérifié","bank_secret":"unsafe"}`, "99100000-0000-4000-8000-000000000011")
	strictResponse := httptest.NewRecorder()
	seller.ServeHTTP(strictResponse, strict)
	if strictResponse.Code != http.StatusUnprocessableEntity || sellerRepository.operation != "" {
		t.Fatalf("unsafe payout field accepted: %d %s", strictResponse.Code, strictResponse.Body.String())
	}

	created := mutationRequest(http.MethodPost, "/api/v3/me/payouts", `{"amount_minor":2500,"currency":"usd","destination_label":"Compte vérifié"}`, "99100000-0000-4000-8000-000000000012")
	createdResponse := httptest.NewRecorder()
	seller.ServeHTTP(createdResponse, created)
	if createdResponse.Code != http.StatusCreated || sellerRepository.operation != "payout-create" || !strings.Contains(createdResponse.Body.String(), `"status":"requested"`) {
		t.Fatalf("payout creation response = %d %s", createdResponse.Code, createdResponse.Body.String())
	}

	forbiddenRepository := &repositoryStub{}
	forbiddenAdmin := newTestMux(forbiddenRepository, identity.Principal{ID: "10000000-0000-4000-8000-000000000001", Verified: true, Permissions: []string{"admin_payouts_list", "admin_payouts_payout", "admin_payouts_reject"}})
	forbiddenRequest := httptest.NewRequest(http.MethodGet, "/api/v3/admin/payouts", nil)
	forbiddenRequest.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	forbiddenResponse := httptest.NewRecorder()
	forbiddenAdmin.ServeHTTP(forbiddenResponse, forbiddenRequest)
	if forbiddenResponse.Code != http.StatusForbidden || forbiddenRepository.operation != "" {
		t.Fatalf("non-admin accessed payouts: %d %s", forbiddenResponse.Code, forbiddenResponse.Body.String())
	}

	adminRepository := &repositoryStub{}
	admin := newTestMux(adminRepository, identity.Principal{ID: "10000000-0000-4000-8000-000000000002", Verified: true, Roles: []string{"admin"}})
	adminList := httptest.NewRequest(http.MethodGet, "/api/v3/admin/payouts?status=requested&currency=usd&search=Compte&page=1", nil)
	adminList.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	adminListResponse := httptest.NewRecorder()
	admin.ServeHTTP(adminListResponse, adminList)
	if adminListResponse.Code != http.StatusOK || adminRepository.operation != "payout-list" {
		t.Fatalf("admin payout list response = %d %s", adminListResponse.Code, adminListResponse.Body.String())
	}

	completedAt := time.Now().UTC().Format(time.RFC3339)
	complete := mutationRequest(http.MethodPost, "/api/v3/admin/payouts/99100000-0000-4000-8000-000000000001/complete", `{"provider":"qa_hosted","provider_reference":"transfer-001-valid","completed_at":"`+completedAt+`"}`, "99100000-0000-4000-8000-000000000013")
	completeResponse := httptest.NewRecorder()
	admin.ServeHTTP(completeResponse, complete)
	if completeResponse.Code != http.StatusOK || adminRepository.operation != "payout-complete" || !strings.Contains(completeResponse.Body.String(), `"status":"completed"`) {
		t.Fatalf("payout completion response = %d %s", completeResponse.Code, completeResponse.Body.String())
	}

	adminRepository.operation = ""
	unsafeProof := mutationRequest(http.MethodPost, "/api/v3/admin/payouts/99100000-0000-4000-8000-000000000001/complete", `{"provider":"qa_hosted","provider_reference":"bad ref","completed_at":"`+completedAt+`"}`, "99100000-0000-4000-8000-000000000014")
	unsafeProofResponse := httptest.NewRecorder()
	admin.ServeHTTP(unsafeProofResponse, unsafeProof)
	if unsafeProofResponse.Code != http.StatusUnprocessableEntity || adminRepository.operation != "" {
		t.Fatalf("unsafe provider proof accepted: %d %s", unsafeProofResponse.Code, unsafeProofResponse.Body.String())
	}

	rejected := mutationRequest(http.MethodPost, "/api/v3/admin/payouts/99100000-0000-4000-8000-000000000001/reject", `{"reason":"Informations de destination non vérifiées."}`, "99100000-0000-4000-8000-000000000015")
	rejectedResponse := httptest.NewRecorder()
	admin.ServeHTTP(rejectedResponse, rejected)
	if rejectedResponse.Code != http.StatusOK || adminRepository.operation != "payout-reject" || !strings.Contains(rejectedResponse.Body.String(), `"status":"rejected"`) {
		t.Fatalf("payout rejection response = %d %s", rejectedResponse.Code, rejectedResponse.Body.String())
	}
}

func TestTaxRoutesArePrivatePermissionedStrictAndCSRFProtected(t *testing.T) {
	buyerRepository := &repositoryStub{}
	buyer := newTestMux(buyerRepository, identity.Principal{ID: "10000000-0000-4000-8000-000000000001", Verified: true})

	documents := httptest.NewRequest(http.MethodGet, "/api/v3/me/orders/40000000-0000-4000-8000-000000000001/tax-documents", nil)
	documents.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	documentsResponse := httptest.NewRecorder()
	buyer.ServeHTTP(documentsResponse, documents)
	if documentsResponse.Code != http.StatusOK || buyerRepository.operation != "tax-documents" || documentsResponse.Header().Get("Cache-Control") != "private, no-store" || !strings.Contains(documentsResponse.Body.String(), `"document_type":"receipt"`) {
		t.Fatalf("tax documents response = %d %s", documentsResponse.Code, documentsResponse.Body.String())
	}

	buyerRepository.operation = ""
	invalidDocument := httptest.NewRequest(http.MethodGet, "/api/v3/me/orders/not-an-order/tax-documents", nil)
	invalidDocument.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	invalidDocumentResponse := httptest.NewRecorder()
	buyer.ServeHTTP(invalidDocumentResponse, invalidDocument)
	if invalidDocumentResponse.Code != http.StatusUnprocessableEntity || buyerRepository.operation != "" {
		t.Fatalf("invalid tax document identifier accepted: %d %s", invalidDocumentResponse.Code, invalidDocumentResponse.Body.String())
	}

	forbiddenRepository := &repositoryStub{}
	forbidden := newTestMux(forbiddenRepository, identity.Principal{ID: "10000000-0000-4000-8000-000000000001", Verified: true, Permissions: []string{"admin_settings_financial", "admin_sales_list"}})
	forbiddenRequest := httptest.NewRequest(http.MethodGet, "/api/v3/admin/tax-rules", nil)
	forbiddenRequest.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	forbiddenResponse := httptest.NewRecorder()
	forbidden.ServeHTTP(forbiddenResponse, forbiddenRequest)
	if forbiddenResponse.Code != http.StatusForbidden || forbiddenRepository.operation != "" {
		t.Fatalf("non-admin accessed tax rules: %d %s", forbiddenResponse.Code, forbiddenResponse.Body.String())
	}

	adminRepository := &repositoryStub{}
	admin := newTestMux(adminRepository, identity.Principal{ID: "10000000-0000-4000-8000-000000000002", Verified: true, Roles: []string{"admin"}})
	listed := httptest.NewRequest(http.MethodGet, "/api/v3/admin/tax-rules?country=za&tax_class=course&status=active&page=1", nil)
	listed.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	listedResponse := httptest.NewRecorder()
	admin.ServeHTTP(listedResponse, listed)
	if listedResponse.Code != http.StatusOK || adminRepository.operation != "tax-rule-list" || !strings.Contains(listedResponse.Body.String(), `"rate_basis_points":1500`) {
		t.Fatalf("tax rule list response = %d %s", listedResponse.Code, listedResponse.Body.String())
	}

	adminRepository.operation = ""
	invalidFilter := httptest.NewRequest(http.MethodGet, "/api/v3/admin/tax-rules?country=ZAF", nil)
	invalidFilter.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	invalidFilterResponse := httptest.NewRecorder()
	admin.ServeHTTP(invalidFilterResponse, invalidFilter)
	if invalidFilterResponse.Code != http.StatusUnprocessableEntity || adminRepository.operation != "" {
		t.Fatalf("invalid tax rule filter accepted: %d %s", invalidFilterResponse.Code, invalidFilterResponse.Body.String())
	}

	validFrom := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	body := `{"country_code":"za","tax_class":"course","name":"TVA cours","rate_basis_points":1500,"status":"active","valid_from":"` + validFrom + `"}`
	withoutCSRF := httptest.NewRequest(http.MethodPost, "/api/v3/admin/tax-rules", strings.NewReader(body))
	withoutCSRF.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	withoutCSRFResponse := httptest.NewRecorder()
	admin.ServeHTTP(withoutCSRFResponse, withoutCSRF)
	if withoutCSRFResponse.Code != http.StatusForbidden {
		t.Fatalf("tax rule mutation bypassed CSRF: %d %s", withoutCSRFResponse.Code, withoutCSRFResponse.Body.String())
	}

	adminRepository.operation = ""
	strict := mutationRequest(http.MethodPost, "/api/v3/admin/tax-rules", strings.TrimSuffix(body, "}")+`,"authority_secret":"unsafe"}`, "99200000-0000-4000-8000-000000000011")
	strictResponse := httptest.NewRecorder()
	admin.ServeHTTP(strictResponse, strict)
	if strictResponse.Code != http.StatusUnprocessableEntity || adminRepository.operation != "" {
		t.Fatalf("unsafe tax rule field accepted: %d %s", strictResponse.Code, strictResponse.Body.String())
	}

	created := mutationRequest(http.MethodPost, "/api/v3/admin/tax-rules", body, "99200000-0000-4000-8000-000000000012")
	createdResponse := httptest.NewRecorder()
	admin.ServeHTTP(createdResponse, created)
	if createdResponse.Code != http.StatusCreated || adminRepository.operation != "tax-rule-create" || !strings.Contains(createdResponse.Body.String(), `"country_code":"ZA"`) {
		t.Fatalf("tax rule creation response = %d %s", createdResponse.Code, createdResponse.Body.String())
	}

	updated := mutationRequest(http.MethodPatch, "/api/v3/admin/tax-rules/99200000-0000-4000-8000-000000000001", strings.Replace(body, `"status":"active"`, `"status":"inactive"`, 1), "99200000-0000-4000-8000-000000000013")
	updatedResponse := httptest.NewRecorder()
	admin.ServeHTTP(updatedResponse, updated)
	if updatedResponse.Code != http.StatusOK || adminRepository.operation != "tax-rule-update" || !strings.Contains(updatedResponse.Body.String(), `"status":"inactive"`) {
		t.Fatalf("tax rule update response = %d %s", updatedResponse.Code, updatedResponse.Body.String())
	}

	start, end := time.Now().UTC().Add(-24*time.Hour).Format(time.RFC3339), time.Now().UTC().Add(24*time.Hour).Format(time.RFC3339)
	summary := httptest.NewRequest(http.MethodGet, "/api/v3/admin/tax-summary?currency=usd&start="+start+"&end="+end, nil)
	summary.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	summaryResponse := httptest.NewRecorder()
	admin.ServeHTTP(summaryResponse, summary)
	if summaryResponse.Code != http.StatusOK || adminRepository.operation != "tax-summary" || !strings.Contains(summaryResponse.Body.String(), `"net_tax_minor":150`) {
		t.Fatalf("tax summary response = %d %s", summaryResponse.Code, summaryResponse.Body.String())
	}
}

func TestProductFulfillmentRoutesAreSellerScopedStrictAndPrivate(t *testing.T) {
	repository := &repositoryStub{}
	mux := newTestMux(repository, identity.Principal{ID: "10000000-0000-4000-8000-000000000001", Verified: true})

	listed := httptest.NewRequest(http.MethodGet, "/api/v3/me/product-fulfillments?status=pending&page=1", nil)
	listed.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	listedResponse := httptest.NewRecorder()
	mux.ServeHTTP(listedResponse, listed)
	if listedResponse.Code != http.StatusOK || repository.operation != "fulfillment-list" || listedResponse.Header().Get("Cache-Control") != "private, no-store" || !strings.Contains(listedResponse.Body.String(), `"total":1`) {
		t.Fatalf("fulfillment list response = %d %s", listedResponse.Code, listedResponse.Body.String())
	}

	repository.operation = ""
	invalidFilter := httptest.NewRequest(http.MethodGet, "/api/v3/me/product-fulfillments?status=refunded", nil)
	invalidFilter.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	invalidFilterResponse := httptest.NewRecorder()
	mux.ServeHTTP(invalidFilterResponse, invalidFilter)
	if invalidFilterResponse.Code != http.StatusUnprocessableEntity || repository.operation != "" {
		t.Fatalf("invalid fulfillment filter accepted: %d %s", invalidFilterResponse.Code, invalidFilterResponse.Body.String())
	}

	withoutCSRF := httptest.NewRequest(http.MethodPatch, "/api/v3/me/product-fulfillments/95000000-0000-4000-8000-000000000001", strings.NewReader(`{"status":"processing"}`))
	withoutCSRF.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	withoutCSRFResponse := httptest.NewRecorder()
	mux.ServeHTTP(withoutCSRFResponse, withoutCSRF)
	if withoutCSRFResponse.Code != http.StatusForbidden {
		t.Fatalf("fulfillment mutation bypassed CSRF: %d %s", withoutCSRFResponse.Code, withoutCSRFResponse.Body.String())
	}

	invalidStatus := mutationRequest(http.MethodPatch, "/api/v3/me/product-fulfillments/95000000-0000-4000-8000-000000000001", `{"status":"refunded"}`, "97000000-0000-4000-8000-000000000001")
	invalidStatusResponse := httptest.NewRecorder()
	mux.ServeHTTP(invalidStatusResponse, invalidStatus)
	if invalidStatusResponse.Code != http.StatusUnprocessableEntity || repository.operation != "" {
		t.Fatalf("invalid fulfillment status accepted: %d %s", invalidStatusResponse.Code, invalidStatusResponse.Body.String())
	}

	updated := mutationRequest(http.MethodPatch, "/api/v3/me/product-fulfillments/95000000-0000-4000-8000-000000000001", `{"status":"processing"}`, "97000000-0000-4000-8000-000000000002")
	updatedResponse := httptest.NewRecorder()
	mux.ServeHTTP(updatedResponse, updated)
	if updatedResponse.Code != http.StatusOK || repository.operation != "fulfillment-update" || updatedResponse.Header().Get("Cache-Control") != "private, no-store" || !strings.Contains(updatedResponse.Body.String(), `"status":"processing"`) {
		t.Fatalf("fulfillment update response = %d %s", updatedResponse.Code, updatedResponse.Body.String())
	}
}

func TestOfflinePaymentAdministrationRequiresAdminAndValidatesMutations(t *testing.T) {
	nonAdminRepository := &repositoryStub{}
	nonAdmin := newTestMux(nonAdminRepository, identity.Principal{ID: "10000000-0000-4000-8000-000000000001", Verified: true, Permissions: []string{"admin_offline_payments_list"}})
	forbidden := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v3/admin/offline-payments", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	nonAdmin.ServeHTTP(forbidden, request)
	if forbidden.Code != http.StatusForbidden || nonAdminRepository.operation != "" {
		t.Fatalf("non-admin accessed queue: %d %s", forbidden.Code, forbidden.Body.String())
	}

	repository := &repositoryStub{}
	admin := newTestMux(repository, identity.Principal{ID: "10000000-0000-4000-8000-000000000002", Verified: true, Roles: []string{"admin"}})
	invalidAccount := mutationRequest(http.MethodPost, "/api/v3/admin/offline-payment-accounts", `{"locale":"fr","title":"Banque QA","instructions":"Transférez le montant.","logo":"","currency":"USD","account_details":{}}`, "80000000-0000-4000-8000-000000000003")
	invalidAccountResponse := httptest.NewRecorder()
	admin.ServeHTTP(invalidAccountResponse, invalidAccount)
	if invalidAccountResponse.Code != http.StatusUnprocessableEntity || repository.operation != "" {
		t.Fatalf("invalid account accepted: %d %s", invalidAccountResponse.Code, invalidAccountResponse.Body.String())
	}

	account := mutationRequest(http.MethodPost, "/api/v3/admin/offline-payment-accounts", `{"locale":"fr","title":"Banque QA","instructions":"Transférez le montant.","logo":"","currency":"USD","account_details":{"IBAN":"QA123"}}`, "80000000-0000-4000-8000-000000000004")
	accountResponse := httptest.NewRecorder()
	admin.ServeHTTP(accountResponse, account)
	if accountResponse.Code != http.StatusCreated || repository.operation != "offline-account-create" {
		t.Fatalf("account response = %d %s", accountResponse.Code, accountResponse.Body.String())
	}

	reject := mutationRequest(http.MethodPost, "/api/v3/admin/offline-payments/60000000-0000-4000-8000-000000000001/reject", `{"reason":""}`, "80000000-0000-4000-8000-000000000005")
	rejectResponse := httptest.NewRecorder()
	admin.ServeHTTP(rejectResponse, reject)
	if rejectResponse.Code != http.StatusUnprocessableEntity {
		t.Fatalf("empty rejection reason accepted: %d %s", rejectResponse.Code, rejectResponse.Body.String())
	}

	approve := mutationRequest(http.MethodPost, "/api/v3/admin/offline-payments/60000000-0000-4000-8000-000000000001/approve", `{"reason":""}`, "80000000-0000-4000-8000-000000000006")
	approveResponse := httptest.NewRecorder()
	admin.ServeHTTP(approveResponse, approve)
	if approveResponse.Code != http.StatusOK || repository.operation != "offline-review" || !strings.Contains(approveResponse.Body.String(), `"status":"approved"`) {
		t.Fatalf("approval response = %d %s", approveResponse.Code, approveResponse.Body.String())
	}

	refundAt := time.Now().UTC().Format(time.RFC3339)
	invalidRefund := mutationRequest(http.MethodPost, "/api/v3/admin/offline-payments/60000000-0000-4000-8000-000000000001/refund", `{"reference_number":"","reason":"ok","refunded_at":"`+refundAt+`"}`, "80000000-0000-4000-8000-000000000007")
	invalidRefundResponse := httptest.NewRecorder()
	admin.ServeHTTP(invalidRefundResponse, invalidRefund)
	if invalidRefundResponse.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid refund accepted: %d %s", invalidRefundResponse.Code, invalidRefundResponse.Body.String())
	}

	refund := mutationRequest(http.MethodPost, "/api/v3/admin/offline-payments/60000000-0000-4000-8000-000000000001/refund", `{"reference_number":"RF-QA-001","reason":"Remboursement confirmé","refunded_at":"`+refundAt+`"}`, "80000000-0000-4000-8000-000000000008")
	refundResponse := httptest.NewRecorder()
	admin.ServeHTTP(refundResponse, refund)
	if refundResponse.Code != http.StatusCreated || repository.operation != "offline-refund" || !strings.Contains(refundResponse.Body.String(), `"amount_minor":12500`) {
		t.Fatalf("refund response = %d %s", refundResponse.Code, refundResponse.Body.String())
	}
}

func TestDiscountAdministrationRequiresAdminAndStrictValidatedMutations(t *testing.T) {
	nonAdminRepository := &repositoryStub{}
	nonAdmin := newTestMux(nonAdminRepository, identity.Principal{ID: "10000000-0000-4000-8000-000000000001", Verified: true, Permissions: []string{"admin_discount_codes_list"}})
	forbiddenRequest := httptest.NewRequest(http.MethodGet, "/api/v3/admin/discount-codes", nil)
	forbiddenRequest.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	forbidden := httptest.NewRecorder()
	nonAdmin.ServeHTTP(forbidden, forbiddenRequest)
	if forbidden.Code != http.StatusForbidden || nonAdminRepository.operation != "" {
		t.Fatalf("non-admin accessed discount codes: %d %s", forbidden.Code, forbidden.Body.String())
	}

	repository := &repositoryStub{}
	admin := newTestMux(repository, identity.Principal{ID: "10000000-0000-4000-8000-000000000002", Verified: true, Roles: []string{"admin"}})
	startsAt, expiresAt := time.Now().UTC().Add(-time.Minute).Format(time.RFC3339), time.Now().UTC().Add(24*time.Hour).Format(time.RFC3339)
	invalidBody := `{"title":"QA","code":"QA20","status":"active","discount_type":"percentage","source":"course","user_scope":"all_users","currency":"USD","percent":20,"minimum_order_minor":0,"usage_limit":1,"course_ids":[],"account_ids":[],"starts_at":"` + startsAt + `","expires_at":"` + expiresAt + `"}`
	invalid := mutationRequest(http.MethodPost, "/api/v3/admin/discount-codes", invalidBody, "95000000-0000-4000-8000-000000000001")
	invalidResponse := httptest.NewRecorder()
	admin.ServeHTTP(invalidResponse, invalid)
	if invalidResponse.Code != http.StatusUnprocessableEntity || repository.operation != "" {
		t.Fatalf("discount without scoped course accepted: %d %s", invalidResponse.Code, invalidResponse.Body.String())
	}

	validBody := `{"title":"Coupon QA","code":"QA20","status":"active","discount_type":"percentage","source":"course","user_scope":"all_users","currency":"USD","percent":20,"minimum_order_minor":0,"usage_limit":1,"private":true,"course_ids":["96000000-0000-4000-8000-000000000001"],"account_ids":[],"starts_at":"` + startsAt + `","expires_at":"` + expiresAt + `"}`
	created := mutationRequest(http.MethodPost, "/api/v3/admin/discount-codes", validBody, "95000000-0000-4000-8000-000000000002")
	createdResponse := httptest.NewRecorder()
	admin.ServeHTTP(createdResponse, created)
	if createdResponse.Code != http.StatusCreated || repository.operation != "discount-create" || !strings.Contains(createdResponse.Body.String(), `"code":"QA20"`) {
		t.Fatalf("discount create response = %d %s", createdResponse.Code, createdResponse.Body.String())
	}

	repository.operation = ""
	listed := httptest.NewRequest(http.MethodGet, "/api/v3/admin/discount-codes?status=active&search=QA&page=1", nil)
	listed.AddCookie(&http.Cookie{Name: "session", Value: "token"})
	listedResponse := httptest.NewRecorder()
	admin.ServeHTTP(listedResponse, listed)
	if listedResponse.Code != http.StatusOK || repository.operation != "discount-list" {
		t.Fatalf("discount list response = %d %s", listedResponse.Code, listedResponse.Body.String())
	}

	updated := mutationRequest(http.MethodPatch, "/api/v3/admin/discount-codes/94000000-0000-4000-8000-000000000001", strings.Replace(validBody, `"status":"active"`, `"status":"inactive"`, 1), "95000000-0000-4000-8000-000000000003")
	updatedResponse := httptest.NewRecorder()
	admin.ServeHTTP(updatedResponse, updated)
	if updatedResponse.Code != http.StatusOK || repository.operation != "discount-update" || !strings.Contains(updatedResponse.Body.String(), `"status":"inactive"`) {
		t.Fatalf("discount update response = %d %s", updatedResponse.Code, updatedResponse.Body.String())
	}

	repository.err = ErrCouponCodeConflict
	conflict := mutationRequest(http.MethodPost, "/api/v3/admin/discount-codes", validBody, "95000000-0000-4000-8000-000000000004")
	conflictResponse := httptest.NewRecorder()
	admin.ServeHTTP(conflictResponse, conflict)
	if conflictResponse.Code != http.StatusConflict || !strings.Contains(conflictResponse.Body.String(), `"coupon_code_conflict"`) {
		t.Fatalf("discount conflict response = %d %s", conflictResponse.Code, conflictResponse.Body.String())
	}
}
