package models

import "testing"

func TestDefaultSeriesColors(t *testing.T) {
	colors := defaultSeriesColors(6)
	if len(colors) != 6 {
		t.Fatalf("expected 6 colors, got %d", len(colors))
	}
	if colors[0].ColorCode != "BK" || colors[0].SlotNo != 1 || colors[5].ColorCode != "LM" {
		t.Fatalf("unexpected color order: %#v", colors)
	}
	if colors[0].DefaultQuantity <= 0 {
		t.Fatalf("expected positive default quantity")
	}
}

func TestNormalizeBlackColorCode(t *testing.T) {
	cases := []struct {
		code string
		name string
		want string
	}{
		{code: "K", name: "黑色", want: "BK"},
		{code: " k ", name: "黑色", want: "BK"},
		{code: "", name: "黑色", want: "BK"},
		{code: "C", name: "青色", want: "C"},
	}
	for _, tc := range cases {
		if got := normalizeBlackColorCode(tc.code, tc.name); got != tc.want {
			t.Fatalf("normalizeBlackColorCode(%q, %q)=%q want %q", tc.code, tc.name, got, tc.want)
		}
	}
}

func TestRoleForCategory(t *testing.T) {
	cases := map[string]string{
		MaterialCategoryInk:       "ink",
		MaterialCategoryPackaging: "packaging",
		MaterialCategoryAuxiliary: "auxiliary",
		MaterialCategoryOther:     "common",
	}
	for category, expected := range cases {
		if got := roleForCategory(category); got != expected {
			t.Fatalf("roleForCategory(%q)=%q want %q", category, got, expected)
		}
	}
}

func TestValidateInkOnlyCustomBOM(t *testing.T) {
	defaultLines := []BOMLine{
		{RawMaterialID: 1, Quantity: 1, ComponentRole: "packaging"},
		{RawMaterialID: 2, Quantity: 0.05, ComponentRole: "ink"},
	}
	valid := []BOMLine{
		{RawMaterialID: 1, Quantity: 1, ComponentRole: "packaging"},
		{RawMaterialID: 3, Quantity: 0.06, ComponentRole: "ink"},
	}
	if err := ValidateInkOnlyCustomBOM(defaultLines, valid); err != nil {
		t.Fatalf("expected ink-only change to pass: %v", err)
	}
	invalid := []BOMLine{
		{RawMaterialID: 1, Quantity: 2, ComponentRole: "packaging"},
		{RawMaterialID: 3, Quantity: 0.06, ComponentRole: "ink"},
	}
	if err := ValidateInkOnlyCustomBOM(defaultLines, invalid); err == nil {
		t.Fatalf("expected public BOM change to fail")
	}
}

func TestCalculateBOMDemandDiff(t *testing.T) {
	before := []BOMLine{{RawMaterialID: 1, Quantity: 0.1, RawMaterialName: "墨水A"}}
	after := []BOMLine{{RawMaterialID: 1, Quantity: 0.2, RawMaterialName: "墨水A"}, {RawMaterialID: 2, Quantity: 1, RawMaterialName: "包装"}}
	diff := calculateBOMDemandDiff(10, before, after)
	if len(diff) != 2 {
		t.Fatalf("expected 2 diff lines, got %#v", diff)
	}
}
