package research

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenAPIContractPublishesResearchRoutes(t *testing.T) {
	contractPath := filepath.Join("..", "..", "api", "openapi.v3.json")
	contents, err := os.ReadFile(contractPath)
	if err != nil {
		t.Fatalf("read OpenAPI contract: %v", err)
	}

	var contract struct {
		OpenAPI string                     `json:"openapi"`
		Paths   map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(contents, &contract); err != nil {
		t.Fatalf("parse OpenAPI contract: %v", err)
	}
	if contract.OpenAPI != "3.1.0" {
		t.Fatalf("unexpected OpenAPI version %q", contract.OpenAPI)
	}

	for _, route := range []string{
		"/api/v3/research",
		"/api/v3/research/subjects",
		"/api/v3/research/authors/{publicId}",
		"/api/v3/research/{publicId}",
		"/api/v3/research/{publicId}/reactions",
		"/api/v3/research/{publicId}/bookmark",
		"/api/v3/research/{publicId}/comments",
		"/api/v3/research/comments/{commentId}/reactions",
		"/api/v3/research/{publicId}/reports",
		"/api/v3/research/comments/{commentId}/reports",
		"/api/v3/research/{publicId}/citations/{format}",
		"/api/v3/research/{publicId}/files/{fileId}/{disposition}",
		"/api/v3/me/research",
		"/api/v3/me/research/options",
		"/api/v3/me/research/{identifier}/editor",
		"/api/v3/me/research/{identifier}/submit",
		"/api/v3/me/research/{identifier}/files",
		"/api/v3/me/research/{identifier}/files/{fileId}",
		"/api/v3/admin/research/moderation",
		"/api/v3/admin/research/{identifier}/moderate",
		"/api/v3/admin/research/reports",
		"/api/v3/admin/research/reports/{reportId}/decide",
	} {
		if _, exists := contract.Paths[route]; !exists {
			t.Errorf("OpenAPI contract omits %s", route)
		}
	}
}
