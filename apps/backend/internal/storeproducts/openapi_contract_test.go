package storeproducts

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

func TestOpenAPIContractPublishesStoreProductRoutes(t *testing.T) {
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
		"get /api/v3/admin/store-products":                                    "listAdminStoreProducts",
		"get /api/v3/admin/store-products/in-house":                           "listAdminInHouseStoreProducts",
		"get /api/v3/admin/store-products/export":                             "exportAdminStoreProducts",
		"get /api/v3/admin/store-products/form-options":                       "listAdminStoreProductFormOptions",
		"get /api/v3/admin/store-products/category-filters/{category}":        "listAdminStoreProductCategoryFilters",
		"get /api/v3/admin/store-products/category-specifications/{category}": "listAdminStoreProductCategorySpecifications",
		"get /api/v3/admin/store-products/{identifier}":                       "getAdminStoreProduct",
		"post /api/v3/admin/store-products":                                   "createAdminStoreProduct",
		"patch /api/v3/admin/store-products/{identifier}":                     "updateAdminStoreProduct",
		"patch /api/v3/admin/store-products/{identifier}/status":              "moderateAdminStoreProduct",
		"delete /api/v3/admin/store-products/{identifier}":                    "deleteAdminStoreProduct",
		"post /api/v3/admin/store-products/{identifier}/faqs":                 "createAdminStoreProductFaq",
		"patch /api/v3/admin/store-products/{identifier}/faqs/{faq}":          "updateAdminStoreProductFaq",
		"delete /api/v3/admin/store-products/{identifier}/faqs/{faq}":         "deleteAdminStoreProductFaq",
		"delete /api/v3/admin/store-products/{identifier}/files/{file}":       "deleteAdminStoreProductFile",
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

// Les trois mutations GET de la source — approve, reject, unpublish — sont
// remplacées par une écriture unique. Aucune opération GET ne doit muter, et
// le contrat ne doit donc porter aucun de ces trois verbes en chemin.
func TestModerationIsNoLongerAGetMutation(t *testing.T) {
	var document struct {
		Paths map[string]map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(loadContract(t), &document); err != nil {
		t.Fatal(err)
	}
	for path, operations := range document.Paths {
		if !strings.HasPrefix(path, "/api/v3/admin/store-products") {
			continue
		}
		for _, forbidden := range []string{"approve", "reject", "unpublish"} {
			if strings.Contains(path, forbidden) {
				t.Fatalf("%s must not be a route of its own: %s", forbidden, path)
			}
		}
		for method := range operations {
			if method == "put" {
				t.Fatalf("unexpected put operation on %s", path)
			}
		}
	}
	status, exists := document.Paths["/api/v3/admin/store-products/{identifier}/status"]["patch"]
	if !exists || status == nil {
		t.Fatal("moderation must be a single versioned PATCH")
	}
}

// Une commission est soit un pourcentage en points de base, soit un montant
// fixe en unités mineures. Le contrat doit publier les deux séparément, et
// tous les montants doivent rester entiers.
func TestCommissionAndAmountsStayIntegerAndSeparated(t *testing.T) {
	var document struct {
		Components struct {
			Schemas map[string]struct {
				Required   []string `json:"required"`
				Properties map[string]struct {
					Type    any      `json:"type"`
					Minimum *int     `json:"minimum"`
					Maximum *int     `json:"maximum"`
					Enum    []string `json:"enum"`
				} `json:"properties"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(loadContract(t), &document); err != nil {
		t.Fatal(err)
	}
	commission, exists := document.Components.Schemas["AdminStoreProductCommission"]
	if !exists {
		t.Fatal("missing AdminStoreProductCommission schema")
	}
	kind := commission.Properties["kind"]
	if len(kind.Enum) != 2 || kind.Enum[0] != "percent" || kind.Enum[1] != "fixed_amount" {
		t.Fatalf("commission kind must be percent or fixed_amount, got %#v", kind.Enum)
	}
	basis := commission.Properties["basis_points"]
	if basis.Type != "integer" || basis.Minimum == nil || *basis.Minimum != 0 || basis.Maximum == nil || *basis.Maximum != 10000 {
		t.Fatalf("basis points must be an integer bounded to 0..10000, got %#v", basis)
	}
	if fixed := commission.Properties["fixed_minor"]; fixed.Type != "integer" {
		t.Fatalf("a fixed commission must be an integer in minor units, got %#v", fixed.Type)
	}
	product, exists := document.Components.Schemas["AdminStoreProduct"]
	if !exists {
		t.Fatal("missing AdminStoreProduct schema")
	}
	var minorFields int
	for field, definition := range product.Properties {
		if !strings.HasSuffix(field, "_minor") {
			continue
		}
		minorFields++
		if definition.Type != "integer" {
			t.Fatalf("AdminStoreProduct.%s must be an integer, got %v", field, definition.Type)
		}
	}
	if minorFields < 3 {
		t.Fatalf("expected price, delivery fee and net income in minor units, found %d", minorFields)
	}
}

// La fiche complète exige ce que la source exigeait : catégorie, vignette et
// au moins une image, plus la version attendue pour l'écriture optimiste.
func TestUpdateContractKeepsTheSourceRequirements(t *testing.T) {
	var document struct {
		Components struct {
			Schemas map[string]struct {
				Required   []string `json:"required"`
				Properties map[string]struct {
					MinItems *int `json:"minItems"`
				} `json:"properties"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(loadContract(t), &document); err != nil {
		t.Fatal(err)
	}
	update, exists := document.Components.Schemas["AdminStoreProductUpdate"]
	if !exists {
		t.Fatal("missing AdminStoreProductUpdate schema")
	}
	required := map[string]bool{}
	for _, field := range update.Required {
		required[field] = true
	}
	for _, field := range []string{"version", "creator_id", "category_id", "status", "title", "summary", "description", "thumbnail", "images"} {
		if !required[field] {
			t.Fatalf("%s must be required on an update", field)
		}
	}
	if images := update.Properties["images"]; images.MinItems == nil || *images.MinItems != 1 {
		t.Fatalf("at least one image is required, got %#v", images.MinItems)
	}
}
