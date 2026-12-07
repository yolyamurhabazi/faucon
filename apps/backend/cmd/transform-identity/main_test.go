package main

import (
	"strings"
	"testing"
)

func TestIdentityTransformIncludesSecurityBoundaries(t *testing.T) {
	steps := identityTransformSteps()
	joined := make([]string, 0, len(steps))
	for _, step := range steps {
		joined = append(joined, step.name+" "+step.sql)
	}
	all := strings.Join(joined, "\n")
	for _, required := range []string{"account_credentials", "account_roles", "role_permissions", "identity_id_map"} {
		if !strings.Contains(all, required) {
			t.Fatalf("identity transform is missing %s", required)
		}
	}
	if strings.Contains(all, "remember_token =") || strings.Contains(all, "remember_token,") {
		t.Fatal("legacy remember tokens must never be copied into the target identity model")
	}
}

func TestSourceTableCountSQLUsesFixedTableName(t *testing.T) {
	query := sourceTableCountSQL("users")
	if !strings.Contains(query, "table_name = 'users'") || !strings.Contains(query, "run_id = $1::uuid") {
		t.Fatalf("unexpected count query: %s", query)
	}
}
