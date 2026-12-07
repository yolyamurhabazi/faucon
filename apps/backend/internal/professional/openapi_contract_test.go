package professional

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenAPIContractPublishesProfessionalProfiles(t *testing.T) {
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
	for _, route := range []string{"/api/v3/profiles", "/api/v3/freelancers", "/api/v3/profiles/{identifier}", "/api/v3/me/professional/dashboard", "/api/v3/me/professional/profile", "/api/v3/me/professional/skills", "/api/v3/me/professional/skills/{skill}/visibility"} {
		if _, ok := contract.Paths[route]; !ok {
			t.Errorf("OpenAPI contract omits %s", route)
		}
	}
	for _, schema := range []string{"ProfessionalSkill", "ProfessionalProfileMetrics", "ProfessionalProfile", "ProfessionalDashboard", "ProfessionalDashboardProfile", "ProfessionalDashboardCounts", "ProfessionalDashboardJobSuggestion", "ProfessionalEditablePortfolio", "ProfessionalManagedSkill", "ProfessionalSkillCatalogItem", "ProfessionalPortfolioEditor", "ProfessionalPortfolioUpdate", "ProfessionalPortfolioSkillAdd", "ProfessionalPortfolioSkillVisibility", "ProfessionalPortfolioMutation"} {
		if _, ok := contract.Components.Schemas[schema]; !ok {
			t.Errorf("OpenAPI contract omits schema %s", schema)
		}
	}
}
