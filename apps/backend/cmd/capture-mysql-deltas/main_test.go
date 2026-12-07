package main

import (
	"encoding/base64"
	"reflect"
	"testing"
)

func TestBuildTLSConfigAllowsExplicitOptOut(t *testing.T) {
	configuration, err := buildTLSConfig("")
	if err != nil || configuration != nil {
		t.Fatalf("empty CA path should leave TLS unset: %#v %v", configuration, err)
	}
}

func TestStableKeyColumnsPrefersPrimaryKey(t *testing.T) {
	indexes := []catalogIndex{
		{Name: "email_unique", Unique: true, Columns: []string{"email"}},
		{Name: "PRIMARY", Unique: true, Columns: []string{"tenant_id", "id"}},
	}
	got := stableKeyColumns(indexes)
	want := []string{"tenant_id", "id"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("stable key = %v, want %v", got, want)
	}
}

func TestMapRowPreservesBinaryDataExplicitly(t *testing.T) {
	binary := []byte{0xff, 0x00, 0x01}
	row, err := mapRow([]catalogColumn{
		{Name: "id", DataType: "bigint", ColumnType: "bigint"},
		{Name: "payload", DataType: "blob", ColumnType: "blob"},
	}, []any{int64(7), binary})
	if err != nil {
		t.Fatalf("map row: %v", err)
	}
	wrapper, ok := row["payload"].(map[string]any)
	if !ok || wrapper["$binary_base64"] != base64.StdEncoding.EncodeToString(binary) {
		t.Fatalf("binary value was not wrapped explicitly: %#v", row["payload"])
	}
}

func TestMapRowNormalizesEnumAndSetLikeMySQLQueries(t *testing.T) {
	row, err := mapRow([]catalogColumn{
		{Name: "visibility", DataType: "enum", ColumnType: "enum('public','members','private')"},
		{Name: "channels", DataType: "set", ColumnType: "set('email','push','sms')"},
	}, []any{int64(2), int64(5)})
	if err != nil {
		t.Fatal(err)
	}
	if row["visibility"] != "members" || row["channels"] != "email,sms" {
		t.Fatalf("unexpected normalized values: %#v", row)
	}
}

func TestParseStringTypeValuesHandlesEscaping(t *testing.T) {
	values, err := parseStringTypeValues(`enum('standard','author''s choice','a,b','c\\d')`, "enum")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"standard", "author's choice", "a,b", `c\d`}
	if !reflect.DeepEqual(values, want) {
		t.Fatalf("values = %#v, want %#v", values, want)
	}
}

func TestBuildSourceKeyRejectsMissingColumn(t *testing.T) {
	if _, err := buildSourceKey([]string{"id"}, map[string]any{"name": "A"}); err == nil {
		t.Fatal("expected missing key column to fail")
	}
}

func TestHashDeltaIsDeterministic(t *testing.T) {
	key := map[string]any{"b": 2, "a": 1}
	payload := map[string]any{"name": "Example", "id": 1}
	first, err := hashDelta("users", "update", key, payload, "binlog.1:20:0")
	if err != nil {
		t.Fatal(err)
	}
	second, err := hashDelta("users", "update", key, payload, "binlog.1:20:0")
	if err != nil {
		t.Fatal(err)
	}
	if first != second || len(first) != 64 {
		t.Fatalf("hash is not deterministic: %s %s", first, second)
	}
}

func TestClassifyDDL(t *testing.T) {
	for input, want := range map[string]string{
		"ALTER TABLE users ADD COLUMN x INT": "alter",
		"CREATE INDEX x ON users(id)":        "create",
		"CREATE USER example@localhost":      "",
		"ALTER USER example@localhost":       "",
		"DROP USER example@localhost":        "",
		"SELECT 1":                           "",
	} {
		if got := classifyDDL(input); got != want {
			t.Fatalf("classifyDDL(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestQueryTargetsDatabaseExcludesAccountDDL(t *testing.T) {
	if queryTargetsDatabase("", "CREATE USER 'lms_cdc'@'localhost'", "lms") {
		t.Fatal("account DDL must not be treated as an application schema change")
	}
	if !queryTargetsDatabase("lms", "ALTER TABLE users ADD COLUMN x INT", "lms") {
		t.Fatal("DDL in the application database must be captured")
	}
	if !queryTargetsDatabase("", "ALTER TABLE `lms`.`users` ADD COLUMN x INT", "lms") {
		t.Fatal("fully qualified application DDL must be captured")
	}
}
