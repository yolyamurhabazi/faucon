package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestSanitizeRowRemovesPersonalAndAuthenticationValues(t *testing.T) {
	s := sanitizer{key: []byte("0123456789abcdef0123456789abcdef")}
	row := map[string]any{
		"id": int64(7), "email": "person@example.com", "full_name": "Real Person",
		"mobile": "+243000000000", "password": "secret-hash", "remember_token": "secret-token",
		"country_id": int64(4), "bio": "private biography",
	}
	changed := s.sanitizeRow("users", row, tablePolicy{Personal: true, Authentication: true, Financial: true})
	if changed != 6 {
		t.Fatalf("changed = %d, want 6", changed)
	}
	if row["id"] != int64(7) || row["country_id"] != int64(4) {
		t.Fatalf("relational fields changed: %#v", row)
	}
	if row["password"] != nil || row["remember_token"] != nil {
		t.Fatalf("authentication secrets remain: %#v", row)
	}
	if !strings.HasSuffix(row["email"].(string), "@example.invalid") {
		t.Fatalf("email was not replaced safely: %#v", row["email"])
	}
}

func TestSanitizationIsDeterministicAndScoped(t *testing.T) {
	s := sanitizer{key: []byte("0123456789abcdef0123456789abcdef")}
	first := map[string]any{"email": "same@example.com", "name": "Same", "amount": 1200}
	second := map[string]any{"email": "same@example.com", "name": "Same", "amount": 1200}
	policy := tablePolicy{Personal: true}
	s.sanitizeRow("contacts", first, policy)
	s.sanitizeRow("contacts", second, policy)
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("deterministic sanitization mismatch: %#v %#v", first, second)
	}
	if first["amount"] != 1200 {
		t.Fatal("non-sensitive amount was modified")
	}
}

func TestClassifyColumnDoesNotMaskForeignKeys(t *testing.T) {
	policy := tablePolicy{Personal: true, Authentication: true, Financial: true}
	for _, column := range []string{"id", "user_id", "account_id", "country_id", "amount", "status"} {
		if got := classifyColumn("users", column, policy); got != "" {
			t.Fatalf("%s classified as %s", column, got)
		}
	}
}

func TestExplicitPrivateCommunicationsAreRedacted(t *testing.T) {
	if got := classifyColumn("professional_messages", "body", tablePolicy{}); got != "text" {
		t.Fatalf("professional message body classified as %q", got)
	}
	if got := classifyColumn("research_contributors", "orcid", tablePolicy{}); got != "identifier" {
		t.Fatalf("research ORCID classified as %q", got)
	}
	if got := classifyColumn("verifications", "code", tablePolicy{Personal: true}); got != "secret" {
		t.Fatalf("verification code classified as %q", got)
	}
}
