package jobcategories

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

func TestOpenAPIContractPublishesJobCategoryRoutes(t *testing.T) {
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
		"get /api/v3/admin/job-categories":                 "listAdminJobCategories",
		"get /api/v3/admin/job-categories/options":         "listAdminJobCategoryOptions",
		"get /api/v3/admin/job-categories/{identifier}":    "getAdminJobCategory",
		"post /api/v3/admin/job-categories":                "createAdminJobCategory",
		"patch /api/v3/admin/job-categories/{identifier}":  "updateAdminJobCategory",
		"delete /api/v3/admin/job-categories/{identifier}": "deleteAdminJobCategory",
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
}

// Les deux champs SEO de bas de page que la source écrivait doivent figurer au
// contrat : sans eux, ce contenu serait perdu à la migration.
func TestTheSeoFieldsSurvive(t *testing.T) {
	var document struct {
		Components struct {
			Schemas map[string]struct {
				Properties map[string]json.RawMessage `json:"properties"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(loadContract(t), &document); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"AdminJobCategory", "AdminJobCategoryTranslation",
		"AdminJobCategoryCreate", "AdminJobCategoryUpdate", "AdminJobCategorySubCategoryInput"} {
		schema, exists := document.Components.Schemas[name]
		if !exists {
			t.Fatalf("missing schema %s", name)
		}
		for _, field := range []string{"bottom_seo_title", "bottom_seo_description"} {
			if _, carried := schema.Properties[field]; !carried {
				t.Fatalf("%s must carry %s", name, field)
			}
		}
	}
}

// La source validait titre, sous-titre et icône obligatoires. Le contrat doit
// les exiger pour la catégorie comme pour chaque sous-catégorie, là où la
// source lisait le sous-titre d'une sous-catégorie sans garde.
func TestTitleSubtitleAndIconStayRequiredEverywhere(t *testing.T) {
	var document struct {
		Components struct {
			Schemas map[string]struct {
				Required   []string `json:"required"`
				Properties map[string]struct {
					MinLength *int `json:"minLength"`
					MaxLength *int `json:"maxLength"`
				} `json:"properties"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(loadContract(t), &document); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"AdminJobCategoryCreate", "AdminJobCategoryUpdate", "AdminJobCategorySubCategoryInput"} {
		schema, exists := document.Components.Schemas[name]
		if !exists {
			t.Fatalf("missing schema %s", name)
		}
		required := map[string]bool{}
		for _, field := range schema.Required {
			required[field] = true
		}
		for _, field := range []string{"title", "subtitle", "icon_path"} {
			if !required[field] {
				t.Fatalf("%s.%s must be required", name, field)
			}
		}
		title := schema.Properties["title"]
		if title.MinLength == nil || *title.MinLength != 3 || title.MaxLength == nil || *title.MaxLength != 255 {
			t.Fatalf("%s.title must be bounded to 3..255, got %#v", name, title)
		}
		if subtitle := schema.Properties["subtitle"]; subtitle.MinLength == nil || *subtitle.MinLength != 3 {
			t.Fatalf("%s.subtitle must require three characters, got %#v", name, subtitle)
		}
	}
}

// La recherche de la source n'avait aucun contrôle d'autorisation. Son
// remplacement doit être une lecture déclarée du contrat, et la matrice la
// garde derrière la permission du domaine.
func TestTheUnguardedSearchIsReplacedByADeclaredRead(t *testing.T) {
	var document struct {
		Paths map[string]map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(loadContract(t), &document); err != nil {
		t.Fatal(err)
	}
	options, exists := document.Paths["/api/v3/admin/job-categories/options"]["get"]
	if !exists || options == nil {
		t.Fatal("the choice list must be a declared GET")
	}
	for path, operations := range document.Paths {
		if !strings.HasPrefix(path, "/api/v3/admin/job-categories") {
			continue
		}
		if strings.Contains(path, "search") {
			t.Fatalf("the unguarded search must not come back: %s", path)
		}
		for method := range operations {
			if method == "put" {
				t.Fatalf("unexpected put operation on %s", path)
			}
		}
	}
}
