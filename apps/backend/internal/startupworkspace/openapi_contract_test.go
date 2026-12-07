package startupworkspace

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenAPIContractPublishesStartupWorkspace(t *testing.T) {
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
	for _, route := range []string{"/api/v3/me/startups", "/api/v3/me/startups/{startup}/invitations", "/api/v3/me/startups/{startup}/invitation-response", "/api/v3/me/startups/{startup}/milestones", "/api/v3/me/startups/programs", "/api/v3/me/startups/programs/{program}/applications", "/api/v3/me/startups/programs/{program}/applications/{application}/decision", "/api/v3/me/startups/{startup}/mentorship-sessions", "/api/v3/me/startups/mentorship-sessions/{session}/status"} {
		if _, ok := contract.Paths[route]; !ok {
			t.Errorf("OpenAPI contract omits %s", route)
		}
	}
	for _, schema := range []string{"StartupWorkspace", "ManagedStartup", "ManagedStartupMember", "ManagedStartupMilestone", "ManagedStartupCreate", "StartupInvitationCreate", "StartupInvitationResponse", "StartupMilestoneCreate", "IncubationProgram", "IncubationApplication", "IncubationProgramCreate", "IncubationApplicationCreate", "IncubationApplicationDecision", "MentorshipSession", "MentorshipSessionCreate", "MentorshipSessionStatus", "StartupMutation"} {
		if _, ok := contract.Components.Schemas[schema]; !ok {
			t.Errorf("OpenAPI contract omits schema %s", schema)
		}
	}
}
