package models

import (
	"fmt"
	"os"
	"testing"
	"time"
)

func TestBatchReplaceInkSeriesAndAuditIntegration(t *testing.T) {
	dsn := os.Getenv("ORDER_SYSTEM_TEST_DSN")
	if dsn == "" {
		t.Skip("ORDER_SYSTEM_TEST_DSN not set")
	}
	InitDB(dsn)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var rawIDs []int64
	for i := 0; i < 4; i++ {
		id, err := AddRawMaterialConfigured(fmt.Sprintf("测试替换墨水%d-%s", i, suffix), "", "升", 0, 0, 1, MaterialCategoryInk, "", "", i+1, nil)
		if err != nil {
			t.Fatal(err)
		}
		rawIDs = append(rawIDs, id)
	}
	sourceID, err := CreateInkSeries("BPS"+suffix, "源墨水", "", []InkSeriesColor{
		{ColorCode: "C", ColorName: "青色", SlotNo: 1, RawMaterialID: int(rawIDs[0])},
		{ColorCode: "M", ColorName: "品红", SlotNo: 2, RawMaterialID: int(rawIDs[1])},
	})
	if err != nil {
		t.Fatal(err)
	}
	targetID, err := CreateInkSeries("BPT"+suffix, "目标墨水", "", []InkSeriesColor{
		{ColorCode: "C", ColorName: "青色", SlotNo: 1, RawMaterialID: int(rawIDs[2])},
		{ColorCode: "M", ColorName: "品红", SlotNo: 2, RawMaterialID: int(rawIDs[3])},
	})
	if err != nil {
		t.Fatal(err)
	}
	seriesID, _, err := CreateProductSeriesWithProducts("BPSER"+suffix, "测试替换系列", 2, sourceID, []ProductSeriesColor{
		{ColorCode: "C", ColorName: "青色", SlotNo: 1, DefaultQuantity: 1},
		{ColorCode: "M", ColorName: "品红", SlotNo: 2, DefaultQuantity: 1},
	}, []int{sourceID}, "个", "", 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		DB.Exec(`DELETE FROM products WHERE product_series_id = ?`, seriesID)
		DB.Exec(`DELETE FROM product_series_bom_items WHERE product_series_id = ?`, seriesID)
		DB.Exec(`DELETE FROM product_series_colors WHERE product_series_id = ?`, seriesID)
		DB.Exec(`DELETE FROM product_series_ink_series WHERE product_series_id = ?`, seriesID)
		DB.Exec(`DELETE FROM product_series_versions WHERE product_series_id = ?`, seriesID)
		DB.Exec(`DELETE FROM product_series WHERE id = ?`, seriesID)
		DB.Exec(`DELETE FROM ink_series_colors WHERE ink_series_id IN (?, ?)`, sourceID, targetID)
		DB.Exec(`DELETE FROM ink_series WHERE id IN (?, ?)`, sourceID, targetID)
		for _, id := range rawIDs {
			DB.Exec(`DELETE FROM raw_materials WHERE id = ?`, id)
		}
	})
	result, err := BatchReplaceProductSeriesInkSeries(sourceID, targetID, seriesID, "测试批量替换", 1)
	if err != nil {
		t.Fatal(err)
	}
	if result.AffectedCount != 1 {
		t.Fatalf("affected=%d", result.AffectedCount)
	}
	detail, err := GetProductSeriesByID(seriesID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.DefaultInkSeriesID != targetID {
		t.Fatalf("default ink=%d", detail.DefaultInkSeriesID)
	}
	foundTarget := false
	for _, item := range detail.AllowedInkSeries {
		if item.ID == sourceID {
			t.Fatalf("source ink still allowed")
		}
		if item.ID == targetID {
			foundTarget = true
		}
	}
	if !foundTarget {
		t.Fatalf("target ink not allowed")
	}
	versions, _ := ListProductSeriesVersions(seriesID)
	if len(versions) < 2 {
		t.Fatalf("versions=%d", len(versions))
	}
	var auditCount int
	if err := DB.QueryRow(`SELECT COUNT(*) FROM bom_change_logs WHERE action_type='replace_ink_series' AND scope_id=?`, seriesID).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if auditCount == 0 {
		t.Fatalf("audit log missing")
	}
}

func TestBindExistingProductsIntegration(t *testing.T) {
	dsn := os.Getenv("ORDER_SYSTEM_TEST_DSN")
	if dsn == "" {
		t.Skip("ORDER_SYSTEM_TEST_DSN not set")
	}
	InitDB(dsn)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var rawID int
	if err := DB.QueryRow(`SELECT id FROM raw_materials ORDER BY id LIMIT 1`).Scan(&rawID); err != nil {
		t.Fatal(err)
	}
	inkID, err := CreateInkSeries("BIND"+suffix, "绑定测试墨水", "", []InkSeriesColor{{ColorCode: "C", ColorName: "青色", SlotNo: 1, RawMaterialID: rawID}})
	if err != nil {
		t.Fatal(err)
	}
	seriesID, _, err := CreateProductSeriesWithProducts("BINDSER"+suffix, "绑定测试系列", 1, inkID, []ProductSeriesColor{{ColorCode: "C", ColorName: "青色", SlotNo: 1, DefaultQuantity: 1}}, []int{inkID}, "个", "", 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	productID, err := AddProductWithConfig("已有未归属产品"+suffix, "", "个", "", 0, 1, 0, "", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		DB.Exec(`DELETE FROM bom_change_logs WHERE action_type='bind_existing_products' AND scope_id=?`, seriesID)
		DB.Exec(`DELETE FROM products WHERE id = ? OR product_series_id = ?`, productID, seriesID)
		DB.Exec(`DELETE FROM product_series_bom_items WHERE product_series_id = ?`, seriesID)
		DB.Exec(`DELETE FROM product_series_colors WHERE product_series_id = ?`, seriesID)
		DB.Exec(`DELETE FROM product_series_ink_series WHERE product_series_id = ?`, seriesID)
		DB.Exec(`DELETE FROM product_series_versions WHERE product_series_id = ?`, seriesID)
		DB.Exec(`DELETE FROM product_series WHERE id = ?`, seriesID)
		DB.Exec(`DELETE FROM ink_series_colors WHERE ink_series_id = ?`, inkID)
		DB.Exec(`DELETE FROM ink_series WHERE id = ?`, inkID)
	})
	if err := BindProductsToProductSeries(seriesID, []ProductSeriesProductBinding{{ProductID: int(productID), ColorCode: "C"}}, 1); err != nil {
		t.Fatal(err)
	}
	var boundSeriesID int
	var colorCode string
	if err := DB.QueryRow(`SELECT product_series_id, color_code FROM products WHERE id = ?`, productID).Scan(&boundSeriesID, &colorCode); err != nil {
		t.Fatal(err)
	}
	if boundSeriesID != seriesID || colorCode != "C" {
		t.Fatalf("series=%d color=%s", boundSeriesID, colorCode)
	}
}
