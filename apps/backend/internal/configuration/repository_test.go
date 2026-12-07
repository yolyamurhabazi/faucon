package configuration

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPublicConfigurationSanitizersExcludeSecretsAndUnsafeValues(t *testing.T) {
	features := booleanMap(map[string]any{"react_home_feed": true, "api_key": "secret", "bad key": true})
	if !features["react_home_feed"] || len(features) != 1 {
		t.Fatalf("unexpected feature projection: %#v", features)
	}
	if safeAsset("javascript:alert(1)") != "" || safeAsset("/assets/brand/logo.png") == "" {
		t.Fatal("asset allowlist is not strict")
	}
	if safeURL("https://evil.example") != "" || safeURL("/classes") != "/classes" {
		t.Fatal("navigation URL allowlist is not strict")
	}
	configuration := defaults()
	configuration.Features = features
	raw, err := json.Marshal(configuration)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "secret") || strings.Contains(string(raw), "api_key") {
		t.Fatalf("private configuration leaked: %s", raw)
	}
}
