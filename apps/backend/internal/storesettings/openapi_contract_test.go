package storesettings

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

func TestOpenAPIContractPublishesStoreSettingsRoutes(t *testing.T) {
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
		"get /api/v3/admin/store-settings":                   "getAdminStoreSettings",
		"patch /api/v3/admin/store-settings":                 "updateAdminStoreSettings",
		"get /api/v3/admin/store-settings/featured-products": "listAdminStoreFeaturedProducts",
		"put /api/v3/admin/store-settings/featured-products": "setAdminStoreFeaturedProducts",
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

// La source rangeait ses dix reglages dans un sac JSON non type. Le contrat
// doit les publier un a un, et chaque taux doit etre un entier borne a
// 0..10000 points de base : un pourcentage flottant n'a pas sa place dans un
// calcul de commission.
func TestEverySettingIsTypedAndBounded(t *testing.T) {
	var document struct {
		Components struct {
			Schemas map[string]struct {
				Required   []string `json:"required"`
				Properties map[string]struct {
					Type    any  `json:"type"`
					Minimum *int `json:"minimum"`
					Maximum *int `json:"maximum"`
				} `json:"properties"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(loadContract(t), &document); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"AdminStoreSettings", "AdminStoreSettingsUpdate"} {
		schema, exists := document.Components.Schemas[name]
		if !exists {
			t.Fatalf("missing schema %s", name)
		}
		booleans := []string{"storefront_enabled", "allow_virtual_products", "allow_physical_products",
			"show_address_in_cart", "address_is_optional", "reviews_enabled"}
		for _, field := range booleans {
			if schema.Properties[field].Type != "boolean" {
				t.Fatalf("%s.%s must be a boolean, got %v", name, field, schema.Properties[field].Type)
			}
		}
		rates := []string{"virtual_commission_basis_points", "physical_commission_basis_points", "tax_basis_points"}
		for _, field := range rates {
			rate := schema.Properties[field]
			if rate.Type != "integer" || rate.Minimum == nil || *rate.Minimum != 0 || rate.Maximum == nil || *rate.Maximum != 10000 {
				t.Fatalf("%s.%s must be an integer in basis points bounded to 0..10000, got %#v", name, field, rate)
			}
		}
		required := map[string]bool{}
		for _, field := range schema.Required {
			required[field] = true
		}
		for _, field := range append(append([]string{}, booleans...), rates...) {
			if !required[field] {
				t.Fatalf("%s.%s must be required: an absent setting is not a default", name, field)
			}
		}
	}
}

// La mise en avant pose l'etat complet, donc un PUT, et elle est bornee : la
// source acceptait une liste de longueur libre.
func TestFeaturedSelectionIsAWholeStateAndBounded(t *testing.T) {
	var document struct {
		Paths map[string]map[string]struct {
			Parameters []struct {
				Ref string `json:"$ref"`
			} `json:"parameters"`
		} `json:"paths"`
		Components struct {
			Schemas map[string]struct {
				Properties map[string]struct {
					MaxItems *int `json:"maxItems"`
				} `json:"properties"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(loadContract(t), &document); err != nil {
		t.Fatal(err)
	}
	featured := document.Paths["/api/v3/admin/store-settings/featured-products"]
	if _, exists := featured["put"]; !exists {
		t.Fatal("the featured selection must be posed by a PUT")
	}
	if _, exists := featured["post"]; exists {
		t.Fatal("a partial append would make the order ambiguous")
	}
	ids := document.Components.Schemas["AdminStoreFeaturedUpdate"].Properties["product_ids"]
	if ids.MaxItems == nil || *ids.MaxItems != 50 {
		t.Fatalf("the selection must be bounded, got %#v", ids.MaxItems)
	}
	// Les deux ecritures exigent une cle d'idempotence.
	for _, write := range []struct{ path, method string }{
		{"/api/v3/admin/store-settings", "patch"},
		{"/api/v3/admin/store-settings/featured-products", "put"},
	} {
		var carries bool
		for _, parameter := range document.Paths[write.path][write.method].Parameters {
			if strings.HasSuffix(parameter.Ref, "/IdempotencyKey") {
				carries = true
			}
		}
		if !carries {
			t.Fatalf("%s %s must require an idempotency key", write.method, write.path)
		}
	}
}
