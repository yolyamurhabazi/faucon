package commerce

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenAPIContractPublishesAuthoritativeCommerce(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "api", "openapi.v3.json"))
	if err != nil {
		t.Fatal(err)
	}
	var contract struct {
		Paths      map[string]json.RawMessage `json:"paths"`
		Components struct {
			Schemas   map[string]json.RawMessage `json:"schemas"`
			Responses map[string]json.RawMessage `json:"responses"`
		} `json:"components"`
	}
	if err := json.Unmarshal(raw, &contract); err != nil {
		t.Fatal(err)
	}
	for _, route := range []string{"/api/v3/me/cart", "/api/v3/cart/courses/{identifier}", "/api/v3/cart/products/{identifier}", "/api/v3/cart/bundles/{identifier}", "/api/v3/cart/meeting-packages/{identifier}", "/api/v3/meeting-packages/{identifier}/acquire", "/api/v3/cart/items/{identifier}", "/api/v3/cart/coupons/validate", "/api/v3/checkout/orders", "/api/v3/me/orders/{identifier}", "/api/v3/me/payments/online", "/api/v3/me/orders/{identifier}/online-payment", "/api/v3/webhooks/payments/{provider}", "/api/v3/me/purchases", "/api/v3/me/event-tickets", "/api/v3/me/event-tickets/{identifier}", "/api/v3/me/events/{identifier}/attendees", "/api/v3/me/events/{identifier}/check-ins", "/api/v3/me/product-fulfillments", "/api/v3/me/product-fulfillments/{identifier}", "/api/v3/orders/{identifier}/offline-payment", "/api/v3/admin/offline-payment-accounts", "/api/v3/admin/discount-codes", "/api/v3/admin/discount-codes/{identifier}", "/api/v3/admin/offline-payments", "/api/v3/admin/financial/transactions", "/api/v3/admin/payment-reconciliations", "/api/v3/admin/payment-reconciliations/{identifier}", "/api/v3/admin/offline-payments/{identifier}/approve", "/api/v3/admin/offline-payments/{identifier}/reject", "/api/v3/admin/offline-payments/{identifier}/refund"} {
		if _, ok := contract.Paths[route]; !ok {
			t.Errorf("OpenAPI contract omits %s", route)
		}
	}
	if _, ok := contract.Paths["/api/v3/cart/event-tickets/{identifier}"]; !ok {
		t.Error("OpenAPI contract omits event ticket cart route")
	}
	if _, ok := contract.Components.Schemas["CommerceCartEventTicket"]; !ok {
		t.Error("OpenAPI contract omits CommerceCartEventTicket")
	}
	if _, ok := contract.Components.Schemas["CommerceCartMeetingPackage"]; !ok {
		t.Error("OpenAPI contract omits CommerceCartMeetingPackage")
	}
	if _, ok := contract.Components.Schemas["MeetingPackageAcquisition"]; !ok {
		t.Error("OpenAPI contract omits MeetingPackageAcquisition")
	}
	for _, schema := range []string{"CommerceCartCourse", "CommerceCartProduct", "CommerceCartBundle", "CommerceProductCartInput", "CommerceCartItem", "CommerceCartTotal", "CommerceCart", "CommerceCartMutationResult", "CommerceCheckoutRequest", "CommerceShippingAddress", "CommerceCouponPreview", "CommerceDiscountCodeAdminInput", "CommerceDiscountCodeAdmin", "CommerceOrderItem", "CommercePaymentMethod", "CommerceOfflinePaymentAccount", "CommerceOfflinePaymentRequest", "CommerceOfflinePaymentSubmit", "CommerceOfflinePaymentAccountCreate", "CommerceOfflinePaymentReview", "OnlinePaymentAvailability", "OnlinePaymentInitiation", "OnlinePaymentEvent", "OnlinePaymentEventResult", "CommerceOrder", "CommercePurchase", "CommerceEventPass", "CommerceEventAttendee", "CommerceEventCheckInInput", "CommerceEventCheckInResult", "CommerceProductFulfillment", "CommerceProductFulfillmentUpdate", "CommerceLedgerEntry", "CommerceFinancialTransaction", "CommercePaymentStatementRecord", "CommercePaymentReconciliationInput", "CommercePaymentReconciliationLine", "CommercePaymentReconciliation", "CommerceCheckoutResult"} {
		if _, ok := contract.Components.Schemas[schema]; !ok {
			t.Errorf("OpenAPI contract omits schema %s", schema)
		}
	}
	if _, ok := contract.Components.Responses["CartMutation"]; !ok {
		t.Error("OpenAPI contract omits CartMutation response")
	}
	if _, ok := contract.Components.Responses["CheckoutOrder"]; !ok {
		t.Error("OpenAPI contract omits CheckoutOrder response")
	}
}
