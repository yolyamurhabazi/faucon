package storereviews

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenAPIContractPublishesStoreReviewAdministrationRoutes(t *testing.T) {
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
		"get /api/v3/admin/store-reviews":                       "listAdminStoreReviews",
		"get /api/v3/admin/store-reviews/{identifier}":          "getAdminStoreReview",
		"patch /api/v3/admin/store-reviews/{identifier}/status": "moderateAdminStoreReview",
		"delete /api/v3/admin/store-reviews/{identifier}":       "deleteAdminStoreReview",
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

// L'administration modère, elle n'écrit jamais le contenu d'un avis : aucune
// opération de création ni de mise à jour du texte ne doit exister.
func TestAdministrationNeverAuthorsAReview(t *testing.T) {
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
		if !strings.HasPrefix(path, "/api/v3/admin/store-reviews") {
			continue
		}
		for method := range operations {
			if method == "post" || method == "put" {
				t.Fatalf("unexpected authoring operation %s %s", method, path)
			}
		}
	}
}
