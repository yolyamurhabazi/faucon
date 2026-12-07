package main

import (
	"reflect"
	"testing"
)

func TestStableKeyColumnsPrefersPrimary(t *testing.T) {
	indexes := []catalogIndex{
		{Name: "slug_unique", Unique: true, Columns: []string{"slug"}},
		{Name: "PRIMARY", Unique: true, Columns: []string{"id"}},
	}
	if got := stableKeyColumns(indexes); !reflect.DeepEqual(got, []string{"id"}) {
		t.Fatalf("stable key = %v", got)
	}
}

func TestBuildSourceKeyIsMinimal(t *testing.T) {
	key, err := buildSourceKey([]string{"tenant_id", "id"}, map[string]any{
		"tenant_id": 2, "id": 8, "private": "not-in-key",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(key) != 2 || key["tenant_id"] != 2 || key["id"] != 8 {
		t.Fatalf("unexpected source key: %#v", key)
	}
}
