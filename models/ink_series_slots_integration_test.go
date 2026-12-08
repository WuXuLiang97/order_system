package models

import (
	"fmt"
	"os"
	"testing"
	"time"
)

func TestInkSeriesUnboundSlotsIntegration(t *testing.T) {
	dsn := os.Getenv("ORDER_SYSTEM_TEST_DSN")
	if dsn == "" {
		t.Skip("ORDER_SYSTEM_TEST_DSN not set")
	}
	InitDB(dsn)
	var rawID int
	if err := DB.QueryRow(`SELECT id FROM raw_materials ORDER BY id LIMIT 1`).Scan(&rawID); err != nil {
		t.Fatal(err)
	}
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	colors := []InkSeriesColor{
		{ColorCode: "BK", ColorName: "黑色", SlotNo: 1, RawMaterialID: rawID},
		{ColorCode: "C", ColorName: "青色", SlotNo: 2, RawMaterialID: rawID},
		{ColorCode: "M", ColorName: "品红", SlotNo: 3, RawMaterialID: rawID},
		{ColorCode: "Y", ColorName: "黄色", SlotNo: 4, RawMaterialID: rawID},
		{ColorCode: "LC", ColorName: "浅青", SlotNo: 5},
		{ColorCode: "LM", ColorName: "浅品红", SlotNo: 6},
	}
	inkID, err := CreateInkSeries("SLOT"+suffix, "槽位测试", "", colors)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		DB.Exec(`DELETE FROM ink_series_colors WHERE ink_series_id = ?`, inkID)
		DB.Exec(`DELETE FROM ink_series WHERE id = ?`, inkID)
	})
	detail, err := GetInkSeriesByID(inkID)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Colors) != 6 {
		t.Fatalf("expected 6 slots, got %d", len(detail.Colors))
	}
	unbound := 0
	for _, c := range detail.Colors {
		if c.RawMaterialID == 0 {
			unbound++
		}
	}
	if unbound != 2 {
		t.Fatalf("expected 2 unbound slots, got %d", unbound)
	}
	colors = append(colors, InkSeriesColor{ColorCode: "G", ColorName: "新增色", SlotNo: 7, RawMaterialID: rawID})
	if err := UpdateInkSeries(inkID, "SLOT"+suffix, "槽位测试", "", 1, colors); err != nil {
		t.Fatal(err)
	}
	detail, err = GetInkSeriesByID(inkID)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Colors) != 7 {
		t.Fatalf("expected 7 slots after add, got %d", len(detail.Colors))
	}
}
