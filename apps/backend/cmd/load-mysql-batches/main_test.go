package main

import (
	"path/filepath"
	"testing"
)

func TestValidateManifestRejectsInconsistentRows(t *testing.T) {
	source := manifest{
		SchemaVersion: 1,
		Source:        "laravel-mysql",
		TableCount:    1,
		RowCount:      2,
		Tables: []manifestTable{{
			Table: "users",
			Rows:  2,
			Batches: []manifestBatch{{
				File: "identity/users/000001.ndjson", Rows: 1,
				SHA256: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			}},
		}},
	}
	if err := validateManifest(source); err == nil {
		t.Fatal("expected inconsistent batch rows to be rejected")
	}
}

func TestValidateManifestVersionTwoRequiresBinlogPosition(t *testing.T) {
	source := manifest{
		SchemaVersion: 2,
		Source:        "laravel-mysql",
		TableCount:    1,
		RowCount:      1,
		Tables: []manifestTable{{
			Table: "users",
			Rows:  1,
			Batches: []manifestBatch{{
				File: "identity/users/000001.ndjson", Rows: 1,
				SHA256: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			}},
		}},
	}
	if err := validateManifest(source); err == nil {
		t.Fatal("expected a missing binary log position to be rejected")
	}

	source.SourcePosition = &sourcePosition{Type: "mysql-binlog", File: "binlog.000001", Position: 4}
	if err := validateManifest(source); err != nil {
		t.Fatalf("expected a valid version 2 manifest: %v", err)
	}
}

func TestValidateManifestVersionThreeRequiresSanitizationAndRejectsCDCPosition(t *testing.T) {
	batch := manifestBatch{
		File: "identity/users/000001.ndjson", Rows: 1,
		SHA256: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	}
	source := manifest{
		SchemaVersion: 3, Source: "laravel-mysql-sanitized", TableCount: 1, RowCount: 1,
		Tables: []manifestTable{{Table: "users", Rows: 1, Batches: []manifestBatch{batch}}},
	}
	if err := validateManifest(source); err == nil {
		t.Fatal("expected missing anonymization metadata to be rejected")
	}
	source.Anonymization = []byte(`{"policy_version":"test","sanitized_fields":1}`)
	if err := validateManifest(source); err != nil {
		t.Fatalf("expected sanitized manifest to pass: %v", err)
	}
	source.SourcePosition = &sourcePosition{Type: "mysql-binlog", File: "binlog.000001", Position: 4}
	if err := validateManifest(source); err == nil {
		t.Fatal("expected sanitized manifest with CDC coordinates to be rejected")
	}
}

func TestSafeBatchPathRejectsTraversalAndAbsolutePaths(t *testing.T) {
	root := t.TempDir()
	if _, err := safeBatchPath(root, "../manifest.json"); err == nil {
		t.Fatal("expected traversal to be rejected")
	}
	if _, err := safeBatchPath(root, filepath.Join(root, "batch.ndjson")); err == nil {
		t.Fatal("expected absolute path to be rejected")
	}
	path, err := safeBatchPath(root, "identity/users/000001.ndjson")
	if err != nil {
		t.Fatalf("expected safe path, got %v", err)
	}
	expected := filepath.Join(root, "identity", "users", "000001.ndjson")
	if path != expected {
		t.Fatalf("expected %s, got %s", expected, path)
	}
}
