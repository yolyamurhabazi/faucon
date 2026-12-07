package freelance

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenAPIIncludesFreelanceWorkspaceContract(t *testing.T) {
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
		t.Fatalf("parse OpenAPI: %v", err)
	}
	for _, route := range []string{
		"/api/v3/me/freelance", "/api/v3/me/freelance/missions", "/api/v3/me/freelance/services",
		"/api/v3/me/freelance/missions/{mission}/proposals", "/api/v3/me/freelance/proposals/{proposal}/accept",
		"/api/v3/me/freelance/contracts/{contract}/accept", "/api/v3/me/freelance/contracts/{contract}/milestones",
		"/api/v3/me/freelance/contracts/{contract}/milestones/{milestone}/submit",
		"/api/v3/me/freelance/contracts/{contract}/milestones/{milestone}/review",
	} {
		if _, ok := contract.Paths[route]; !ok {
			t.Errorf("OpenAPI contract omits %s", route)
		}
	}
	for _, schema := range []string{"FreelanceWorkspace", "FreelanceMission", "FreelanceService", "FreelanceProposal", "FreelanceContract", "FreelanceMilestone", "FreelanceMutationResult"} {
		if _, ok := contract.Components.Schemas[schema]; !ok {
			t.Errorf("OpenAPI contract omits schema %s", schema)
		}
	}
}
