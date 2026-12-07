package storehighlights

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenAPIContractPublishesStoreHighlightRoutes(t *testing.T) {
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
		"get /api/v3/admin/store-highlights/featured":                  "listAdminStoreFeaturedHighlights",
		"get /api/v3/admin/store-highlights/featured/category-options": "listAdminStoreFeaturedHighlightCategoryOptions",
		"get /api/v3/admin/store-highlights/featured/{identifier}":     "getAdminStoreFeaturedHighlight",
		"post /api/v3/admin/store-highlights/featured":                 "createAdminStoreFeaturedHighlight",
		"patch /api/v3/admin/store-highlights/featured/{identifier}":   "updateAdminStoreFeaturedHighlight",
		"delete /api/v3/admin/store-highlights/featured/{identifier}":  "deleteAdminStoreFeaturedHighlight",
		"get /api/v3/admin/store-highlights/top":                       "listAdminStoreTopHighlights",
		"get /api/v3/admin/store-highlights/top/category-options":      "listAdminStoreTopHighlightCategoryOptions",
		"get /api/v3/admin/store-highlights/top/{identifier}":          "getAdminStoreTopHighlight",
		"post /api/v3/admin/store-highlights/top":                      "createAdminStoreTopHighlight",
		"patch /api/v3/admin/store-highlights/top/{identifier}":        "updateAdminStoreTopHighlight",
		"delete /api/v3/admin/store-highlights/top/{identifier}":       "deleteAdminStoreTopHighlight",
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

// Les deux emplacements doivent rester distincts : une permission partagée
// donnerait accès à la vitrine depuis les têtes de gondole.
func TestPlacementsKeepTheirHistoricalPermission(t *testing.T) {
	if permissions[PlacementFeatured] != "admin_store_featured_categories" {
		t.Fatalf("unexpected featured permission: %s", permissions[PlacementFeatured])
	}
	if permissions[PlacementTop] != "admin_store_top_categories" {
		t.Fatalf("unexpected top permission: %s", permissions[PlacementTop])
	}
	if permissions[PlacementFeatured] == permissions[PlacementTop] {
		t.Fatal("placements must not share a permission")
	}
	if !PlacementFeatured.Valid() || !PlacementTop.Valid() || Placement("other").Valid() {
		t.Fatal("placement validation is wrong")
	}
}
