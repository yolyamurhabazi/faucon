package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateReportRejectsFailedAssertion(t *testing.T) {
	report := runReport{
		Run:        runSummary{Status: "reconciled"},
		Assertions: []reportAssertion{{Name: "rows", Passed: false}},
	}
	if err := validateReport(report); err == nil {
		t.Fatal("expected failed assertion to reject report")
	}
}

func TestWriteReportCreatesChecksum(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.json")
	report := runReport{SchemaVersion: 1, Run: runSummary{Status: "reconciled"}}
	resolved, checksum, err := writeReport(path, report)
	if err != nil {
		t.Fatalf("write report: %v", err)
	}
	if resolved != path || len(checksum) != 64 {
		t.Fatalf("unexpected output: %s %s", resolved, checksum)
	}
	contents, err := os.ReadFile(path + ".sha256")
	if err != nil {
		t.Fatalf("read checksum: %v", err)
	}
	if !strings.Contains(string(contents), checksum) {
		t.Fatalf("checksum file does not contain digest: %s", contents)
	}
}
