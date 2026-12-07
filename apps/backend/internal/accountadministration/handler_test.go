package accountadministration

import "testing"

func TestNormalizeAdministrativeMobile(t *testing.T) {
	tests := []struct {
		input string
		want  string
		valid bool
	}{
		{"+243 810-123-456", "+243810123456", true},
		{"(011) 555.0182", "0115550182", true},
		{"", "", true},
		{"abc1234567", "", false},
		{"+12", "", false},
		{"++243810123456", "", false},
	}
	for _, test := range tests {
		got, valid := normalizeMobile(test.input)
		if got != test.want || valid != test.valid {
			t.Fatalf("normalizeMobile(%q) = %q,%t; want %q,%t", test.input, got, valid, test.want, test.valid)
		}
	}
}

func TestSafeAdministrativeCSVCell(t *testing.T) {
	for input, expected := range map[string]string{
		"=HYPERLINK(\"https://invalid\")": "'=HYPERLINK(\"https://invalid\")",
		"+243810123456":                   "'+243810123456",
		" normal":                         " normal",
		"line\r\nbreak":                   "line  break",
	} {
		if got := safeCSVCell(input); got != expected {
			t.Fatalf("safeCSVCell(%q) = %q; want %q", input, got, expected)
		}
	}
}
