package storediscounts

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenAPIContractPublishesStoreDiscountRoutes(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "api", "openapi.v3.json"))
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Paths map[string]map[string]struct {
			OperationID string                `json:"operationId"`
			Security    []map[string][]string `json:"security"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(content, &document); err != nil {
		t.Fatal(err)
	}
	expected := map[string]string{
		"get /api/v3/admin/store-discounts":                 "listAdminStoreDiscounts",
		"get /api/v3/admin/store-discounts/product-options": "listAdminStoreDiscountProductOptions",
		"get /api/v3/admin/store-discounts/{identifier}":    "getAdminStoreDiscount",
		"post /api/v3/admin/store-discounts":                "createAdminStoreDiscount",
		"patch /api/v3/admin/store-discounts/{identifier}":  "updateAdminStoreDiscount",
		"delete /api/v3/admin/store-discounts/{identifier}": "deleteAdminStoreDiscount",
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

// Une remise porte un invariant financier : tous ses montants restent des
// entiers en unités mineures, et son pourcentage un entier borné.
func TestStoreDiscountAmountsAreIntegers(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "api", "openapi.v3.json"))
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Components struct {
			Schemas map[string]struct {
				Properties map[string]struct {
					Type    any  `json:"type"`
					Minimum *int `json:"minimum"`
					Maximum *int `json:"maximum"`
				} `json:"properties"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(content, &document); err != nil {
		t.Fatal(err)
	}
	discount, exists := document.Components.Schemas["AdminStoreDiscount"]
	if !exists {
		t.Fatal("missing AdminStoreDiscount schema")
	}
	var minorFields int
	for field, definition := range discount.Properties {
		if !strings.HasSuffix(field, "_minor") {
			continue
		}
		minorFields++
		if definition.Type != "integer" {
			t.Fatalf("AdminStoreDiscount.%s must be an integer, got %v", field, definition.Type)
		}
	}
	if minorFields < 2 {
		t.Fatalf("expected the price and the discounted price in minor units, found %d", minorFields)
	}
	percent := discount.Properties["percent"]
	if percent.Type != "integer" || percent.Minimum == nil || *percent.Minimum != 1 || percent.Maximum == nil || *percent.Maximum != 100 {
		t.Fatalf("percent must be an integer bounded to 1..100, got %#v", percent)
	}
	// Les deux corps d'écriture doivent borner le pourcentage de la même
	// façon : une remise de 0 % ou de 150 % n'a aucun sens.
	for _, name := range []string{"AdminStoreDiscountCreate", "AdminStoreDiscountUpdate"} {
		schema, exists := document.Components.Schemas[name]
		if !exists {
			t.Fatalf("missing schema %s", name)
		}
		bounded := schema.Properties["percent"]
		if bounded.Minimum == nil || *bounded.Minimum != 1 || bounded.Maximum == nil || *bounded.Maximum != 100 {
			t.Fatalf("%s.percent must be bounded to 1..100, got %#v", name, bounded)
		}
	}
}

// Toute écriture exige une clé d'idempotence : une remise créée deux fois
// chevaucherait sa jumelle et ferait échouer la contrainte d'exclusion.
func TestStoreDiscountWritesRequireAnIdempotencyKey(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "api", "openapi.v3.json"))
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Paths map[string]map[string]struct {
			Parameters []struct {
				Ref  string `json:"$ref"`
				Name string `json:"name"`
			} `json:"parameters"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(content, &document); err != nil {
		t.Fatal(err)
	}
	writes := []struct{ path, method string }{
		{"/api/v3/admin/store-discounts", "post"},
		{"/api/v3/admin/store-discounts/{identifier}", "patch"},
		{"/api/v3/admin/store-discounts/{identifier}", "delete"},
	}
	for _, write := range writes {
		path, method := write.path, write.method
		operation := document.Paths[path][method]
		var carries bool
		for _, parameter := range operation.Parameters {
			if strings.HasSuffix(parameter.Ref, "/IdempotencyKey") || parameter.Name == "Idempotency-Key" {
				carries = true
			}
		}
		if !carries {
			t.Fatalf("%s %s must require an idempotency key", method, path)
		}
	}
}
