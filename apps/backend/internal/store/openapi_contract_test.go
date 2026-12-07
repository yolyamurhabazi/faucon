package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenAPIIncludesStoreCatalogue(t *testing.T) {
	path := filepath.Join("..", "..", "api", "openapi.v3.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	paths, ok := document["paths"].(map[string]any)
	if !ok {
		t.Fatal("paths missing")
	}
	for _, route := range []string{"/api/v3/products", "/api/v3/products/categories", "/api/v3/products/{identifier}", "/api/v3/me/products", "/api/v3/me/products/{identifier}", "/api/v3/me/products/{identifier}/submit", "/api/v3/me/products/{identifier}/files", "/api/v3/me/products/{identifier}/files/{file}", "/api/v3/products/{identifier}/files/{file}/download", "/api/v3/admin/products/moderation", "/api/v3/admin/products/{identifier}/moderate"} {
		if _, ok := paths[route]; !ok {
			t.Fatalf("route %s missing", route)
		}
	}
	components := document["components"].(map[string]any)
	schemas := components["schemas"].(map[string]any)
	for _, schema := range []string{"StoreCategory", "StoreMedia", "StoreProduct", "StoreProductInput", "StoreProductMutation", "StoreProductFile", "StoreProductFileMetadata", "StoreProductFileUpload", "StoreProductFileMutation"} {
		if _, ok := schemas[schema]; !ok {
			t.Fatalf("schema %s missing", schema)
		}
	}
}
