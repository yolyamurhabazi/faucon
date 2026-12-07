package main

import "testing"

func TestNewCountCheckPreservesAuditValues(t *testing.T) {
	expected := map[string]any{"rows": int64(12)}
	actual := map[string]any{"rows": int64(12)}
	check := newCountCheck("migration", "rows", "users", "", expected, actual, true)

	if !check.Passed || check.Domain != "migration" || check.SourceTable != "users" {
		t.Fatalf("unexpected check: %#v", check)
	}
	if check.Expected["rows"] != int64(12) || check.Actual["rows"] != int64(12) {
		t.Fatalf("audit values were not preserved: %#v", check)
	}
}

func TestResearchMappingsUseExplicitTargets(t *testing.T) {
	want := map[string]string{
		"research_records":    "records",
		"research_references": "bibliographic_references",
		"research_skill":      "record_skills",
	}
	for source, target := range want {
		if researchTargetTables[source] != target {
			t.Fatalf("mapping %s = %q, want %q", source, researchTargetTables[source], target)
		}
	}
}
