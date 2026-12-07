package productbadgeadministration

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenAPIContractPublishesProductBadgeAdministrationRoutes(t *testing.T) {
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
		"get /api/v3/admin/product-badges":                                   "listAdminProductBadges",
		"post /api/v3/admin/product-badges":                                  "createAdminProductBadge",
		"get /api/v3/admin/product-badges/content-options":                   "listAdminProductBadgeContentOptions",
		"get /api/v3/admin/product-badges/{badgeID}":                         "getAdminProductBadge",
		"patch /api/v3/admin/product-badges/{badgeID}":                       "updateAdminProductBadge",
		"delete /api/v3/admin/product-badges/{badgeID}":                      "deleteAdminProductBadge",
		"post /api/v3/admin/product-badges/{badgeID}/contents":               "addAdminProductBadgeContent",
		"delete /api/v3/admin/product-badges/{badgeID}/contents/{contentID}": "deleteAdminProductBadgeContent",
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
