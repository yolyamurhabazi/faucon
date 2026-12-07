package relationships

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenAPIContractPublishesProfessionalNetwork(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "api", "openapi.v3.json"))
	if err != nil {
		t.Fatal(err)
	}
	var contract struct {
		Paths      map[string]json.RawMessage `json:"paths"`
		Components struct {
			Schemas map[string]json.RawMessage `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(raw, &contract); err != nil {
		t.Fatal(err)
	}
	for _, route := range []string{
		"/api/v3/me/network",
		"/api/v3/me/network/connections/{accountID}",
		"/api/v3/me/network/connections/{connectionID}/respond",
		"/api/v3/me/network/connections/{connectionID}",
		"/api/v3/me/network/follows/{accountID}",
		"/api/v3/me/network/blocks/{accountID}",
	} {
		if _, ok := contract.Paths[route]; !ok {
			t.Errorf("OpenAPI contract omits %s", route)
		}
	}
	for _, schema := range []string{
		"ProfessionalNetworkPerson", "ProfessionalRelationship", "ProfessionalNetworkCounts",
		"ProfessionalNetworkWorkspace", "ProfessionalRelationshipAction",
		"ProfessionalRelationshipMutationEnvelope", "ProfessionalConnectionDecision", "ProfessionalBlockInput",
	} {
		if _, ok := contract.Components.Schemas[schema]; !ok {
			t.Errorf("OpenAPI contract omits schema %s", schema)
		}
	}
}
