package handlers

import "testing"

func TestNormalizeProductionItemsMergesDuplicates(t *testing.T) {
	merged, err := normalizeProductionItems([]productionItemRequest{
		{ProductID: 11, Quantity: 2},
		{ProductID: 22, Quantity: 1},
		{ProductID: 11, Quantity: 3.5},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(merged) != 2 {
		t.Fatalf("expected 2 merged rows, got %d", len(merged))
	}
	if merged[0].ProductID != 11 || merged[0].Quantity != 5.5 {
		t.Fatalf("expected product 11 quantity 5.5, got %#v", merged[0])
	}
	if merged[1].ProductID != 22 || merged[1].Quantity != 1 {
		t.Fatalf("expected product 22 quantity 1, got %#v", merged[1])
	}
}

func TestNormalizeProductionItemsRejectsInvalidRows(t *testing.T) {
	cases := []struct {
		name  string
		items []productionItemRequest
	}{
		{"empty", nil},
		{"missing product", []productionItemRequest{{ProductID: 0, Quantity: 1}}},
		{"zero quantity", []productionItemRequest{{ProductID: 1, Quantity: 0}}},
		{"negative quantity", []productionItemRequest{{ProductID: 1, Quantity: -1}}},
	}
	for _, c := range cases {
		if _, err := normalizeProductionItems(c.items); err == nil {
			t.Fatalf("[%s] expected error, got nil", c.name)
		}
	}
}

func TestNormalizeProductionItemsKeepsOrderItemsSeparate(t *testing.T) {
	merged, err := normalizeProductionItems([]productionItemRequest{
		{ProductID: 11, OrderItemID: 100, InkSeriesID: 1, Quantity: 2, BOM: []productionBOMRequest{{RawMaterialID: 7, ActualQuantity: 0.2}}},
		{ProductID: 11, OrderItemID: 101, InkSeriesID: 2, Quantity: 3, BOM: []productionBOMRequest{{RawMaterialID: 8, ActualQuantity: 0.3}}},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(merged) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(merged))
	}
	if merged[0].OrderItemID != 100 || merged[1].OrderItemID != 101 {
		t.Fatalf("order item rows were merged incorrectly: %#v", merged)
	}
}

func TestMergeProductionBOM(t *testing.T) {
	got := mergeProductionBOM(
		[]productionBOMRequest{{RawMaterialID: 7, ActualQuantity: 0.2}, {RawMaterialID: 8, ActualQuantity: 0.1}},
		[]productionBOMRequest{{RawMaterialID: 7, ActualQuantity: 0.3}},
	)
	if len(got) != 2 {
		t.Fatalf("expected 2 lines, got %#v", got)
	}
	byID := map[int]float64{}
	for _, item := range got {
		byID[item.RawMaterialID] = item.ActualQuantity
	}
	if byID[7] < 0.499 || byID[7] > 0.501 {
		t.Fatalf("unexpected merged quantity: %#v", byID)
	}
}
