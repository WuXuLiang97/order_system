package handlers

import (
	"fmt"
	"os"
	"testing"
	"time"

	"order-system/models"
)

func TestProduceOneProductUsesOrderSnapshotIntegration(t *testing.T) {
	dsn := os.Getenv("ORDER_SYSTEM_TEST_DSN")
	if dsn == "" {
		t.Skip("ORDER_SYSTEM_TEST_DSN not set")
	}
	models.InitDB(dsn)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	rawID, err := models.AddRawMaterialConfigured("测试生产墨水"+suffix, "", "升", 100, 0, 2, models.MaterialCategoryInk, "C", "青色", 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	inkID, err := models.CreateInkSeries("TPINK"+suffix, "测试生产墨水", "", []models.InkSeriesColor{{ColorCode: "C", ColorName: "青色", SlotNo: 1, RawMaterialID: int(rawID)}})
	if err != nil {
		t.Fatal(err)
	}
	seriesID, productIDs, err := models.CreateProductSeriesWithProducts("TP"+suffix, "测试生产产品", 1, inkID, []models.ProductSeriesColor{{ColorCode: "C", ColorName: "青色", SlotNo: 1, DefaultQuantity: 1}}, []int{inkID}, "个", "", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	orderNo := "TP-ORDER-" + suffix
	t.Cleanup(func() {
		models.DB.Exec(`DELETE FROM production_bom_usage WHERE product_id IN (SELECT id FROM products WHERE product_series_id = ?)`, seriesID)
		models.DB.Exec(`DELETE FROM stock_movements WHERE item_type='product' AND item_id IN (SELECT id FROM products WHERE product_series_id = ?)`, seriesID)
		models.DB.Exec(`DELETE FROM stock_movements WHERE item_type='raw_material' AND item_id = ?`, rawID)
		models.DB.Exec(`DELETE FROM orders WHERE order_no = ?`, orderNo)
		models.DB.Exec(`DELETE FROM products WHERE product_series_id = ?`, seriesID)
		models.DB.Exec(`DELETE FROM product_series_bom_items WHERE product_series_id = ?`, seriesID)
		models.DB.Exec(`DELETE FROM product_series_colors WHERE product_series_id = ?`, seriesID)
		models.DB.Exec(`DELETE FROM product_series_ink_series WHERE product_series_id = ?`, seriesID)
		models.DB.Exec(`DELETE FROM product_series_versions WHERE product_series_id = ?`, seriesID)
		models.DB.Exec(`DELETE FROM product_series WHERE id = ?`, seriesID)
		models.DB.Exec(`DELETE FROM ink_series_colors WHERE ink_series_id = ?`, inkID)
		models.DB.Exec(`DELETE FROM ink_series WHERE id = ?`, inkID)
		models.DB.Exec(`DELETE FROM raw_materials WHERE id = ?`, rawID)
	})
	res, err := models.DB.Exec(`INSERT INTO orders (order_no, customer_name, total_amount, status) VALUES (?, '测试生产客户', 20, 0)`, orderNo)
	if err != nil {
		t.Fatal(err)
	}
	orderID, _ := res.LastInsertId()
	res, err = models.DB.Exec(`INSERT INTO order_items (order_id, product_id, quantity, price, ink_series_id) VALUES (?, ?, 2, 10, ?)`, orderID, productIDs[0], inkID)
	if err != nil {
		t.Fatal(err)
	}
	itemID, _ := res.LastInsertId()
	lines, resolved, err := models.ResolveProductBOMTx(models.DB, productIDs[0], inkID)
	if err != nil {
		t.Fatal(err)
	}
	tx, _ := models.DB.Begin()
	if err := models.InsertOrderItemBOMSnapshotTx(tx, int(orderID), int(itemID), productIDs[0], resolved, 2, lines, models.BOMSourceResolved); err != nil {
		t.Fatal(err)
	}
	if err := models.CaptureOrderItemBOMVersionTx(tx, int(orderID), int(itemID), "测试初始", 0, lines); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	tx, _ = models.DB.Begin()
	result, err := produceOneProductTx(tx, productionItemRequest{
		ProductID: productIDs[0], OrderItemID: int(itemID), Quantity: 2,
		BOM: []productionBOMRequest{{RawMaterialID: int(rawID), ActualQuantity: 1.5}},
	}, "TP-SC-"+suffix, "TP-BATCH-"+suffix, "测试生产", time.Now(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if result.MaterialCost != 3 {
		t.Fatalf("material cost=%v", result.MaterialCost)
	}
	var actualQty float64
	if err := models.DB.QueryRow(`SELECT actual_quantity FROM production_bom_usage WHERE order_item_id = ?`, itemID).Scan(&actualQty); err != nil {
		t.Fatal(err)
	}
	if actualQty != 1.5 {
		t.Fatalf("actual qty=%v", actualQty)
	}
	var rawStock, productStock float64
	models.DB.QueryRow(`SELECT stock FROM raw_materials WHERE id = ?`, rawID).Scan(&rawStock)
	models.DB.QueryRow(`SELECT stock FROM products WHERE id = ?`, productIDs[0]).Scan(&productStock)
	if rawStock != 98.5 || productStock != 2 {
		t.Fatalf("raw=%v product=%v", rawStock, productStock)
	}
}
