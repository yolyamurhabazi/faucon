package main

import "testing"

func TestKeyHashIsIndependentOfMapInsertionOrder(t *testing.T) {
	first, err := keyHash(map[string]any{"id": 8, "tenant": 2})
	if err != nil {
		t.Fatal(err)
	}
	second, err := keyHash(map[string]any{"tenant": 2, "id": 8})
	if err != nil {
		t.Fatal(err)
	}
	if first != second || len(first) != 64 {
		t.Fatalf("key hash is unstable: %s %s", first, second)
	}
}

func TestBuildSourceKeyRejectsMissingKey(t *testing.T) {
	if _, err := buildSourceKey([]string{"id"}, map[string]any{"name": "x"}); err == nil {
		t.Fatal("expected a missing key column to fail")
	}
}
