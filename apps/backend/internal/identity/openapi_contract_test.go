package identity

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenAPIContractPublishesSessionSecurity(t *testing.T) {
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
	for _, route := range []string{"/api/v3/auth/sessions", "/api/v3/auth/sessions/{session}", "/api/v3/auth/mfa", "/api/v3/auth/mfa/totp/enroll", "/api/v3/auth/mfa/totp/confirm", "/api/v3/auth/mfa/totp/disable", "/api/v3/auth/mfa/login"} {
		if _, ok := contract.Paths[route]; !ok {
			t.Fatalf("missing session security OpenAPI path %s", route)
		}
	}
	for _, schema := range []string{"ActiveSession", "MFAStatus", "MFAEnrollment", "MFAProof", "MFALoginProof", "MFAEnrollmentConfirmation", "MFAChallengeResponse", "AuthenticatedLoginResponse"} {
		if _, ok := contract.Components.Schemas[schema]; !ok {
			t.Fatalf("missing %s OpenAPI schema", schema)
		}
	}
}
