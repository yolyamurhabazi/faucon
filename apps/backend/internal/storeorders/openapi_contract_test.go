package storeorders

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func loadContract(t *testing.T) []byte {
	t.Helper()
	content, err := os.ReadFile(filepath.Join("..", "..", "api", "openapi.v3.json"))
	if err != nil {
		t.Fatal(err)
	}
	return content
}

func TestOpenAPIContractPublishesStoreOrderRoutes(t *testing.T) {
	var document struct {
		Paths map[string]map[string]struct {
			OperationID string                `json:"operationId"`
			Security    []map[string][]string `json:"security"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(loadContract(t), &document); err != nil {
		t.Fatal(err)
	}
	expected := map[string]string{
		"get /api/v3/admin/store-orders":                              "listAdminStoreOrders",
		"get /api/v3/admin/store-orders/in-house":                     "listAdminInHouseStoreOrders",
		"get /api/v3/admin/store-orders/export":                       "exportAdminStoreOrders",
		"get /api/v3/admin/store-orders/{identifier}":                 "getAdminStoreOrderLine",
		"get /api/v3/admin/store-orders/{identifier}/invoice":         "getAdminStoreOrderInvoice",
		"patch /api/v3/admin/store-orders/{identifier}/tracking-code": "setAdminStoreOrderTrackingCode",
		"post /api/v3/admin/store-orders/{identifier}/refund":         "refundAdminStoreOrderLine",
	}
	for key, operationID := range expected {
		parts := strings.SplitN(key, " ", 2)
		operation, exists := document.Paths[parts[1]][parts[0]]
		if !exists || operation.OperationID != operationID {
			t.Fatalf("missing OpenAPI operation %s", key)
		}
		if len(operation.Security) != 1 {
			t.Fatalf("session security is missing for %s", key)
		}
		if _, exists := operation.Security[0]["sessionCookie"]; !exists {
			t.Fatalf("session cookie security is missing for %s", key)
		}
		if parts[0] != "get" {
			if _, exists := operation.Security[0]["csrfHeader"]; !exists {
				t.Fatalf("CSRF security is missing for %s", key)
			}
		}
	}
}

// Le défaut le plus grave de la source : le remboursement était une mutation
// GET. Le contrat doit interdire qu'il le redevienne — aucune opération GET du
// préfixe ne doit porter « refund » dans son chemin.
func TestRefundIsNeverAGetMutation(t *testing.T) {
	var document struct {
		Paths map[string]map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(loadContract(t), &document); err != nil {
		t.Fatal(err)
	}
	for path, operations := range document.Paths {
		if !strings.HasPrefix(path, "/api/v3/admin/store-orders") {
			continue
		}
		if !strings.Contains(path, "refund") {
			continue
		}
		for method := range operations {
			if method == "get" {
				t.Fatalf("a refund must never be reachable by GET: %s", path)
			}
		}
	}
	refund, exists := document.Paths["/api/v3/admin/store-orders/{identifier}/refund"]["post"]
	if !exists || refund == nil {
		t.Fatal("the refund must be a POST")
	}
}

// Un remboursement exige une clé d'idempotence : sans elle, un second appel
// rembourserait une seconde fois, ce que faisait la source.
func TestRefundRequiresAnIdempotencyKey(t *testing.T) {
	var document struct {
		Paths map[string]map[string]struct {
			Parameters []struct {
				Ref  string `json:"$ref"`
				Name string `json:"name"`
			} `json:"parameters"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(loadContract(t), &document); err != nil {
		t.Fatal(err)
	}
	writes := []struct{ path, method string }{
		{"/api/v3/admin/store-orders/{identifier}/refund", "post"},
		{"/api/v3/admin/store-orders/{identifier}/tracking-code", "patch"},
	}
	for _, write := range writes {
		var carries bool
		for _, parameter := range document.Paths[write.path][write.method].Parameters {
			if strings.HasSuffix(parameter.Ref, "/IdempotencyKey") || parameter.Name == "Idempotency-Key" {
				carries = true
			}
		}
		if !carries {
			t.Fatalf("%s %s must require an idempotency key", write.method, write.path)
		}
	}
}

// Le reçu d'un remboursement publie les trois parts réversées et le
// renversement du grand livre : sans elles, la réconciliation est aveugle.
func TestRefundReceiptPublishesItsLedgerReversal(t *testing.T) {
	var document struct {
		Components struct {
			Schemas map[string]struct {
				Required   []string `json:"required"`
				Properties map[string]struct {
					Type    any  `json:"type"`
					Minimum *int `json:"minimum"`
				} `json:"properties"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(loadContract(t), &document); err != nil {
		t.Fatal(err)
	}
	receipt, exists := document.Components.Schemas["AdminStoreOrderRefundReceipt"]
	if !exists {
		t.Fatal("missing AdminStoreOrderRefundReceipt schema")
	}
	required := map[string]bool{}
	for _, field := range receipt.Required {
		required[field] = true
	}
	for _, field := range []string{"refund_id", "reversal_transaction_id", "amount_minor", "seller_net_minor", "commission_minor", "tax_minor"} {
		if !required[field] {
			t.Fatalf("%s must be published on a refund receipt", field)
		}
	}
	for field, definition := range receipt.Properties {
		if !strings.HasSuffix(field, "_minor") {
			continue
		}
		if definition.Type != "integer" {
			t.Fatalf("AdminStoreOrderRefundReceipt.%s must be an integer, got %v", field, definition.Type)
		}
	}
	if amount := receipt.Properties["amount_minor"]; amount.Minimum == nil || *amount.Minimum != 1 {
		t.Fatalf("a refund of zero is not a refund, got %#v", amount.Minimum)
	}
}
