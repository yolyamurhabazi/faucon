package projectworkspace

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenAPIContractPublishesProjectWorkspace(t *testing.T) {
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
	if _, ok := contract.Paths["/api/v3/me/projects"]; !ok {
		t.Fatal("missing project workspace OpenAPI path")
	}
	for _, schema := range []string{"ManagedProject", "ManagedProjectCreate", "ManagedProjectCreateResult"} {
		if _, ok := contract.Components.Schemas[schema]; !ok {
			t.Fatalf("missing project workspace schema %s", schema)
		}
	}
}
