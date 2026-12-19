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

func TestPurchaseMaterialSearchConfigReturnsParentOrderID(t *testing.T) {
	config, ok := searchConfigs["purchase_material"]
	if !ok {
		t.Fatal("purchase_material search config is missing")
	}
	if config.parentExpr != "t.purchase_order_id" {
		t.Fatalf("purchase_material parentExpr = %q, want %q", config.parentExpr, "t.purchase_order_id")
	}
}

func TestSanitizeFulltextTerm(t *testing.T) {
	if got := sanitizeFulltextTerm("+5001-青*"); got != " 5001 青 " {
		t.Fatalf("unexpected sanitize result: %q", got)
	}
}
