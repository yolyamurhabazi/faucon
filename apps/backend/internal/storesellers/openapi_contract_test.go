package storesellers

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenAPIContractPublishesStoreSellerRoutes(t *testing.T) {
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
		"get /api/v3/admin/store-sellers":                "listAdminStoreSellers",
		"get /api/v3/admin/store-sellers/filter-options": "listAdminStoreSellerFilterOptions",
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
	}
}

// La tranche des vendeurs est un écran de lecture : elle n'expose aucune
// écriture, donc le contrat ne doit porter que des opérations GET. Le compte
// lui-même reste administré par la tranche des comptes utilisateurs.
func TestStoreSellerContractStaysReadOnly(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "api", "openapi.v3.json"))
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Paths map[string]map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(content, &document); err != nil {
		t.Fatal(err)
	}
	for path, operations := range document.Paths {
		if !strings.HasPrefix(path, "/api/v3/admin/store-sellers") {
			continue
		}
		for method := range operations {
			if method != "get" && method != "parameters" {
				t.Fatalf("unexpected write operation %s %s", method, path)
			}
		}
	}
}

// Les montants d'un vendeur restent en unités mineures entières : aucun
// flottant ne doit apparaître dans le contrat financier de l'écran.
func TestStoreSellerAmountsAreIntegerMinorUnits(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "api", "openapi.v3.json"))
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Components struct {
			Schemas map[string]struct {
				Properties map[string]struct {
					Type any `json:"type"`
				} `json:"properties"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(content, &document); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"AdminStoreSeller", "AdminStoreSellerSummary"} {
		schema, exists := document.Components.Schemas[name]
		if !exists {
			t.Fatalf("missing schema %s", name)
		}
		var minorFields int
		for field, definition := range schema.Properties {
			if !strings.HasSuffix(field, "_minor") {
				continue
			}
			minorFields++
			if definition.Type != "integer" {
				t.Fatalf("%s.%s must be an integer, got %v", name, field, definition.Type)
			}
		}
		if minorFields == 0 {
			t.Fatalf("%s publishes no minor-unit amount", name)
		}
	}
}
