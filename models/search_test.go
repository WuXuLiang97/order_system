package models

import "testing"

func TestParseSearchTerms(t *testing.T) {
	terms := parseSearchTerms(" 5001  青，70ml; 瓶 ")
	if len(terms) != 4 {
		t.Fatalf("unexpected terms: %#v", terms)
	}
	if terms[0] != "5001" || terms[1] != "青" || terms[2] != "70ml" || terms[3] != "瓶" {
		t.Fatalf("unexpected terms: %#v", terms)
	}
}

func TestSanitizeFulltextTerm(t *testing.T) {
	if got := sanitizeFulltextTerm("+5001-青*"); got != " 5001 青 " {
		t.Fatalf("unexpected sanitize result: %q", got)
	}
}
