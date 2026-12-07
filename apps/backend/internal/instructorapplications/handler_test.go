package instructorapplications

import "testing"

func TestNormalizeUUIDsRejectsInvalidInputAndDeduplicatesValidValues(t *testing.T) {
	const first = "7812184c-1e6b-4aae-a8c8-19493f5345f2"
	const second = "8652df80-f45a-43cd-bcd8-b4c09a6a183f"

	values, valid := normalizeUUIDs([]string{" " + first + " ", first, second})
	if !valid {
		t.Fatal("expected valid UUIDs to be accepted")
	}
	if len(values) != 2 || values[0] != first || values[1] != second {
		t.Fatalf("expected stable deduplication, got %#v", values)
	}

	if values, valid = normalizeUUIDs([]string{first, "not-a-uuid"}); valid || values != nil {
		t.Fatalf("expected the complete input to be rejected, got %#v", values)
	}
}
