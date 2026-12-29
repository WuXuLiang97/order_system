package models

import (
	"fmt"
	"os"
	"testing"
	"time"
)

func TestPackagingLifecycleIntegration(t *testing.T) {
	dsn := os.Getenv("ORDER_SYSTEM_TEST_DSN")
	if dsn == "" {
		t.Skip("ORDER_SYSTEM_TEST_DSN not set")
	}
	InitDB(dsn)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	rawID, err := AddRawMaterialConfigured("测试彩盒"+suffix, "", "个", 20, 0, 2.5, MaterialCategoryPackaging, "", "", 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	productID64, err := AddProductWithConfig("测试包装产品"+suffix, "", "个", "裸包", 3, 10, 0, "", "")
	if err != nil {
		t.Fatal(err)
	}
	productID := int(productID64)
	orderNo := "PKG-TEST-" + suffix
	t.Cleanup(func() {
		DB.Exec("DELETE FROM stock_movements WHERE reference_no = ?", "PKG-OUT-"+suffix)
		DB.Exec("DELETE FROM stock_movements WHERE item_type = ? AND item_id = ?", InventoryItemProduct, productID)
		DB.Exec("DELETE FROM orders WHERE order_no = ?", orderNo)
		DB.Exec("DELETE FROM products WHERE id = ?", productID)
		DB.Exec("DELETE FROM raw_materials WHERE id = ?", rawID)
	})

	options, err := GetProductPackagingOptions(productID)
	if err != nil {
		t.Fatal(err)
	}
	if len(options) != 1 || !options[0].IsBare {
		t.Fatalf("expected default bare option, got %#v", options)
	}
	inputs := []PackagingOptionInput{{Name: "标准彩盒", Items: []PackagingBOMItem{{RawMaterialID: int(rawID), Quantity: 1}}}}
	if err := SaveProductPackagingOptions(productID, inputs); err != nil {
		t.Fatal(err)
	}
	options, err = GetProductPackagingOptions(productID)
	if err != nil {
		t.Fatal(err)
	}
	if len(options) != 2 {
		t.Fatalf("expected bare + box options, got %d", len(options))
	}
	allOptions, err := GetAllActivePackagingOptionsByProduct()
	if err != nil || len(allOptions[productID]) != 2 {
		t.Fatalf("expected product list options, got %#v err=%v", allOptions[productID], err)
	}
	box := options[1]
	if box.Name != "标准彩盒" || len(box.Items) != 1 || box.Items[0].RawMaterialID != int(rawID) {
		t.Fatalf("unexpected box option: %#v", box)
	}

	resolved, lines, err := ResolveOrderItemPackagingTx(DB, productID, box.ID)
	if err != nil {
		t.Fatal(err)
	}
	if resolved == nil || resolved.Name != "标准彩盒" || len(lines) != 1 {
		t.Fatalf("unexpected resolve result: option=%#v lines=%#v", resolved, lines)
	}
	bareOption, bareLines, err := ResolveOrderItemPackagingTx(DB, productID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if bareOption == nil || !bareOption.IsBare || len(bareLines) != 0 {
		t.Fatalf("expected default bare resolve, got %#v %#v", bareOption, bareLines)
	}

	res, err := DB.Exec(`INSERT INTO orders (order_no, customer_name, total_amount, status) VALUES (?, '包装测试客户', 30, 0)`, orderNo)
	if err != nil {
		t.Fatal(err)
	}
	orderID, _ := res.LastInsertId()
	res, err = DB.Exec(`INSERT INTO order_items
		(order_id, product_id, quantity, price, ink_series_id, packaging_option_id, packaging_option_name)
		VALUES (?, ?, 3, 10, 0, ?, ?)`, orderID, productID, box.ID, box.Name)
	if err != nil {
		t.Fatal(err)
	}
	orderItemID, _ := res.LastInsertId()
	tx, err := DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := InsertOrderItemPackagingSnapshotTx(tx, int(orderID), int(orderItemID), productID, box.ID, box.Name, 3, lines); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	demand, err := PackagingDemandFromOpenOrders()
	if err != nil {
		t.Fatal(err)
	}
	if demand[int(rawID)] != 3 {
		t.Fatalf("packaging demand=%v want 3", demand[int(rawID)])
	}

	tx, err = DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ConsumeOrderItemPackagingTx(tx, 900000+orderItemID, "PKG-OUT-"+suffix, int(orderItemID), 2, time.Now(), 0); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var stock float64
	if err := DB.QueryRow("SELECT stock FROM raw_materials WHERE id = ?", rawID).Scan(&stock); err != nil {
		t.Fatal(err)
	}
	if stock != 18 {
		t.Fatalf("raw material stock=%v want 18", stock)
	}
}
