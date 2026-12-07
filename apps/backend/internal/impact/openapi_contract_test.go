package impact

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenAPIContractPublishesImpactGoals(t *testing.T) {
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
		"/api/v3/me/impact/goals",
		"/api/v3/me/impact/goals/{goalID}",
		"/api/v3/me/impact/goals/{goalID}/paths",
		"/api/v3/me/impact/paths/{pathID}/steps/{stepID}",
		"/api/v3/me/impact/goals/{goalID}/outcomes",
	} {
		if _, ok := contract.Paths[route]; !ok {
			t.Errorf("OpenAPI contract omits %s", route)
		}
	}
	for _, schema := range []string{
		"ImpactSkillOption", "ImpactGoalSummary", "ImpactWorkspace", "ImpactGoalCreate",
		"ImpactGoalSkill", "ImpactPathStep", "ImpactPath", "ImpactOutcome",
		"ImpactEvidenceOption", "ImpactProgress", "ImpactGoal", "ImpactStepUpdate",
		"ImpactOutcomeCreate", "ImpactMutationEnvelope",
	} {
		if _, ok := contract.Components.Schemas[schema]; !ok {
			t.Errorf("OpenAPI contract omits schema %s", schema)
		}
	}
}
