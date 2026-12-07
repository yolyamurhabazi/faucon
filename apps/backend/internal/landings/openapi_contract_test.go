package landings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenAPIContractPublishesLandingRoute(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "api", "openapi.v3.json"))
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Paths map[string]map[string]struct {
			OperationID string                `json:"operationId"`
			Security    []map[string][]string `json:"security"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	operation, exists := document.Paths["/api/v3/landings/{slug}"]["get"]
	if !exists || operation.OperationID != "getPublicLanding" {
		t.Fatal("public landing OpenAPI operation is missing")
	}
	if len(operation.Security) != 0 {
		t.Fatal("public landing operation must not require a session")
	}
}
