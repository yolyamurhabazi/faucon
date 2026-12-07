package jobreferentials

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func loadContract(t *testing.T) []byte {
	t.Helper()
	content, err := os.ReadFile(filepath.Join("..", "..", "api", "openapi.v3.json"))
	if err != nil {
		t.Fatal(err)
	}
	return content
}

func TestOpenAPIContractPublishesBothReferentials(t *testing.T) {
	var document struct {
		Paths map[string]map[string]struct {
			OperationID string                `json:"operationId"`
			Security    []map[string][]string `json:"security"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(loadContract(t), &document); err != nil {
		t.Fatal(err)
	}
	expected := map[string]string{
		"get /api/v3/admin/job-employment-types":                  "listAdminJobEmploymentTypes",
		"get /api/v3/admin/job-employment-types/{identifier}":     "getAdminJobEmploymentType",
		"post /api/v3/admin/job-employment-types":                 "createAdminJobEmploymentType",
		"patch /api/v3/admin/job-employment-types/{identifier}":   "updateAdminJobEmploymentType",
		"delete /api/v3/admin/job-employment-types/{identifier}":  "deleteAdminJobEmploymentType",
		"get /api/v3/admin/job-experience-levels":                 "listAdminJobExperienceLevels",
		"get /api/v3/admin/job-experience-levels/{identifier}":    "getAdminJobExperienceLevel",
		"post /api/v3/admin/job-experience-levels":                "createAdminJobExperienceLevel",
		"patch /api/v3/admin/job-experience-levels/{identifier}":  "updateAdminJobExperienceLevel",
		"delete /api/v3/admin/job-experience-levels/{identifier}": "deleteAdminJobExperienceLevel",
	}
	for key, operationID := range expected {
		parts := strings.SplitN(key, " ", 2)
		operation, exists := document.Paths[parts[1]][parts[0]]
		if !exists || operation.OperationID != operationID {
			t.Fatalf("missing OpenAPI operation %s", key)
		}
		if len(operation.Security) != 1 {
			t.Fatalf("session security is missing for %s", key)
		}
		if _, exists := operation.Security[0]["sessionCookie"]; !exists {
			t.Fatalf("session cookie security is missing for %s", key)
		}
		if parts[0] != "get" {
			if _, exists := operation.Security[0]["csrfHeader"]; !exists {
				t.Fatalf("CSRF security is missing for %s", key)
			}
		}
	}
	// Les deux référentiels restent deux surfaces distinctes : la source avait
	// deux permissions, et un préfixe commun les aurait fusionnées.
	for path := range document.Paths {
		if strings.HasPrefix(path, "/api/v3/admin/job-referentials") {
			t.Fatalf("the two referentials must not share a prefix: %s", path)
		}
	}
}

// La source validait `title => max:255` et `icon => required`. Le contrat doit
// exiger les deux, à la création comme à la modification.
func TestTitleAndIconStayRequired(t *testing.T) {
	var document struct {
		Components struct {
			Schemas map[string]struct {
				Required             []string `json:"required"`
				AdditionalProperties *bool    `json:"additionalProperties"`
				Properties           map[string]struct {
					MinLength *int `json:"minLength"`
					MaxLength *int `json:"maxLength"`
					Minimum   *int `json:"minimum"`
				} `json:"properties"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(loadContract(t), &document); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"AdminJobReferentialCreate", "AdminJobReferentialUpdate"} {
		schema, exists := document.Components.Schemas[name]
		if !exists {
			t.Fatalf("missing schema %s", name)
		}
		if schema.AdditionalProperties == nil || *schema.AdditionalProperties {
			t.Fatalf("%s must refuse unknown keys", name)
		}
		required := map[string]bool{}
		for _, field := range schema.Required {
			required[field] = true
		}
		for _, field := range []string{"locale", "title", "icon_path", "active"} {
			if !required[field] {
				t.Fatalf("%s.%s must be required", name, field)
			}
		}
		title := schema.Properties["title"]
		if title.MinLength == nil || *title.MinLength != 3 || title.MaxLength == nil || *title.MaxLength != 255 {
			t.Fatalf("%s.title must be bounded to 3..255, got %#v", name, title)
		}
		if icon := schema.Properties["icon_path"]; icon.MinLength == nil || *icon.MinLength != 1 {
			t.Fatalf("%s.icon_path must not be empty, got %#v", name, icon)
		}
	}
	// La modification et la suppression exigent la version : la source n'avait
	// aucun verrou optimiste.
	for _, name := range []string{"AdminJobReferentialUpdate", "AdminJobReferentialDelete"} {
		schema := document.Components.Schemas[name]
		version := schema.Properties["version"]
		if version.Minimum == nil || *version.Minimum != 1 {
			t.Fatalf("%s.version must be at least 1, got %#v", name, version)
		}
	}
}

// Les deux permissions de la source restent séparées, et la matrice les
// déclare exactement comme les routes les exigent.
func TestEachReferentialKeepsItsOwnPermission(t *testing.T) {
	seen := map[string]string{}
	for _, kind := range Kinds() {
		if seen[kind.Permission] != "" {
			t.Fatalf("%s and %s share the permission %s", seen[kind.Permission], kind.Slug, kind.Permission)
		}
		seen[kind.Permission] = kind.Slug
	}
	if len(seen) != 2 {
		t.Fatalf("expected two distinct permissions, got %d", len(seen))
	}
	if _, err := KindBySlug("job-categories"); err == nil {
		t.Fatal("an unknown referential must be refused")
	}
}
