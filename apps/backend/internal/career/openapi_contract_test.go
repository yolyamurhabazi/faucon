package career

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenAPIContractPublishesJobs(t *testing.T) {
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
		"/api/v3/jobs", "/api/v3/jobs/{identifier}", "/api/v3/me/jobs/{identifier}/application",
		"/api/v3/jobs/{identifier}/applications", "/api/v3/me/job-applications", "/api/v3/me/job-applications/{application}/withdraw",
		"/api/v3/recruiter/jobs/{identifier}/applications", "/api/v3/recruiter/jobs/{identifier}/applications/{application}",
		"/api/v3/recruiter/jobs/{identifier}/applications/{application}/interviews",
	} {
		if _, ok := contract.Paths[route]; !ok {
			t.Errorf("OpenAPI contract omits %s", route)
		}
	}
	for _, schema := range []string{"ProfessionalJob", "JobSalary", "JobApplication", "JobApplicationContext", "JobInterview", "JobApplicationPipelineUpdate"} {
		if _, ok := contract.Components.Schemas[schema]; !ok {
			t.Errorf("OpenAPI contract omits schema %s", schema)
		}
	}
}
