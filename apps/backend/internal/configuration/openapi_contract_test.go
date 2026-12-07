package configuration

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenAPIContractPublishesPublicConfiguration(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "api", "openapi.v3.json"))
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Paths map[string]map[string]struct {
			OperationID string                `json:"operationId"`
			Security    []map[string][]string `json:"security"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	operation, exists := document.Paths["/api/v3/configuration/public"]["get"]
	if !exists || operation.OperationID != "getPublicConfiguration" || len(operation.Security) != 0 {
		t.Fatal("public configuration operation is missing or protected")
	}
	adminRead, readExists := document.Paths["/api/v3/admin/configuration/public"]["get"]
	adminUpdate, updateExists := document.Paths["/api/v3/admin/configuration/public"]["patch"]
	if !readExists || !updateExists || adminRead.OperationID != "getAdminPublicConfiguration" || adminUpdate.OperationID != "updateAdminPublicConfiguration" || len(adminRead.Security) == 0 || len(adminUpdate.Security) == 0 {
		t.Fatal("administrative configuration operations are missing or public")
	}
}
