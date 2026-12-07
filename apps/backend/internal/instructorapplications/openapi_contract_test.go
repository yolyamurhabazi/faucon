package instructorapplications

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenAPIContractPublishesInstructorApplicationRoutes(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "api", "openapi.v3.json"))
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Paths map[string]map[string]struct {
			OperationID string                `json:"operationId"`
			Security    []map[string][]string `json:"security"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(content, &document); err != nil {
		t.Fatal(err)
	}
	expected := map[string]string{
		"get /api/v3/me/instructor-application":                                      "getMyInstructorApplication",
		"put /api/v3/me/instructor-application":                                      "saveMyInstructorApplicationDraft",
		"post /api/v3/me/instructor-application/files":                               "uploadMyInstructorApplicationFile",
		"delete /api/v3/me/instructor-application/files/{fileID}":                    "deleteMyInstructorApplicationFile",
		"post /api/v3/me/instructor-application/submit":                              "submitMyInstructorApplication",
		"get /api/v3/admin/instructor-applications":                                  "listAdminInstructorApplications",
		"get /api/v3/admin/instructor-applications/{applicationID}":                  "getAdminInstructorApplication",
		"get /api/v3/admin/instructor-applications/{applicationID}/files/{fileID}":   "viewAdminInstructorApplicationFile",
		"post /api/v3/admin/instructor-applications/{applicationID}/accept":          "acceptAdminInstructorApplication",
		"post /api/v3/admin/instructor-applications/{applicationID}/request-changes": "requestChangesAdminInstructorApplication",
		"post /api/v3/admin/instructor-applications/{applicationID}/reject":          "rejectAdminInstructorApplication",
	}
	for key, operationID := range expected {
		var method, path string
		for index, character := range key {
			if character == ' ' {
				method, path = key[:index], key[index+1:]
				break
			}
		}
		operation, exists := document.Paths[path][method]
		if !exists || operation.OperationID != operationID {
			t.Fatalf("missing OpenAPI operation %s", key)
		}
		if len(operation.Security) != 1 || len(operation.Security[0]["sessionCookie"]) != 0 {
			t.Fatalf("session security is missing for %s", key)
		}
		if method != "get" {
			if _, exists := operation.Security[0]["csrfHeader"]; !exists {
				t.Fatalf("CSRF security is missing for %s", key)
			}
		}
	}
}
