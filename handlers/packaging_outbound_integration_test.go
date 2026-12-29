package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"order-system/models"
)

func TestPackagingOutboundDeductAndRestoreIntegration(t *testing.T) {
	dsn := os.Getenv("ORDER_SYSTEM_TEST_DSN")
	if dsn == "" {
		t.Skip("ORDER_SYSTEM_TEST_DSN not set")
	}
	models.InitDB(dsn)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	rawID, err := models.AddRawMaterialConfigured("出库测试彩盒"+suffix, "", "个", 20, 0, 2, models.MaterialCategoryPackaging, "", "", 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	productID64, err := models.AddProductWithConfig("出库测试产品"+suffix, "", "个", "裸包", 10, 10, 0, "", "")
	if err != nil {
		t.Fatal(err)
	}
	productID := int(productID64)
	if err := models.SaveProductPackagingOptions(productID, []models.PackagingOptionInput{{
		Name: "标准彩盒", Items: []models.PackagingBOMItem{{RawMaterialID: int(rawID), Quantity: 1}},
	}}); err != nil {
		t.Fatal(err)
	}
	options, err := models.GetProductPackagingOptions(productID)
	if err != nil || len(options) != 2 {
		t.Fatalf("load options: %v %#v", err, options)
	}
	box := options[1]
	option, lines, err := models.ResolveOrderItemPackagingTx(models.DB, productID, box.ID)
	if err != nil {
		t.Fatal(err)
	}
	orderNo := "PKG-OUT-TEST-" + suffix
	res, err := models.DB.Exec(`INSERT INTO orders (order_no, customer_name, total_amount, status) VALUES (?, '出库包装客户', 30, 1)`, orderNo)
	if err != nil {
		t.Fatal(err)
	}
	orderID, _ := res.LastInsertId()
	res, err = models.DB.Exec(`INSERT INTO order_items
		(order_id, product_id, quantity, price, ink_series_id, packaging_option_id, packaging_option_name)
		VALUES (?, ?, 3, 10, 0, ?, ?)`, orderID, productID, option.ID, option.Name)
	if err != nil {
		t.Fatal(err)
	}
	orderItemID, _ := res.LastInsertId()
	tx, err := models.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := models.ReserveProductForOrderTx(tx, int(orderID), int(orderItemID), productID, 3); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := models.InsertOrderItemPackagingSnapshotTx(tx, int(orderID), int(orderItemID), productID, option.ID, option.Name, 3, lines); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	outboundID := 0
	outboundNo := ""
	t.Cleanup(func() {
		models.DB.Exec("DELETE FROM stock_movements WHERE reference_no = ?", outboundNo)
		models.DB.Exec("DELETE FROM orders WHERE order_no = ?", orderNo)
		models.DB.Exec("DELETE FROM products WHERE id = ?", productID)
		models.DB.Exec("DELETE FROM raw_materials WHERE id = ?", rawID)
	})

	payload := map[string]interface{}{
		"out_date": time.Now().Format("2006-01-02"), "receiver": "出库包装客户", "settlement_method": "现金",
		"order_id": orderID, "items": []map[string]interface{}{{"order_item_id": orderItemID, "product_id": productID, "quantity": 2}},
	}
	body, _ := json.Marshal(payload)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/outbounds/create", bytes.NewReader(body))
	CreateProductOutbound(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create outbound status=%d body=%s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID         int    `json:"id"`
		OutboundNo string `json:"outbound_no"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	outboundID = created.ID
	outboundNo = created.OutboundNo
	if outboundID <= 0 {
		t.Fatalf("missing outbound id: %s", rec.Body.String())
	}
	var productStock, rawStock float64
	models.DB.QueryRow("SELECT stock FROM products WHERE id = ?", productID).Scan(&productStock)
	models.DB.QueryRow("SELECT stock FROM raw_materials WHERE id = ?", rawID).Scan(&rawStock)
	if productStock != 8 || rawStock != 18 {
		t.Fatalf("after outbound product=%v raw=%v", productStock, rawStock)
	}
	items, err := models.GetProductOutboundItems(outboundID)
	if err != nil || len(items) != 1 || items[0].PackagingName != "标准彩盒" {
		t.Fatalf("outbound snapshot items=%#v err=%v", items, err)
	}
	var consumeCount int
	models.DB.QueryRow("SELECT COUNT(*) FROM stock_movements WHERE item_type='raw_material' AND item_id=? AND movement_type='packaging_consume' AND order_item_id=?", rawID, orderItemID).Scan(&consumeCount)
	if consumeCount != 1 {
		t.Fatalf("packaging_consume count=%d", consumeCount)
	}

	delRec := httptest.NewRecorder()
	delReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/outbounds/delete?id=%d", outboundID), nil)
	DeleteProductOutbound(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("delete outbound status=%d body=%s", delRec.Code, delRec.Body.String())
	}
	models.DB.QueryRow("SELECT stock FROM products WHERE id = ?", productID).Scan(&productStock)
	models.DB.QueryRow("SELECT stock FROM raw_materials WHERE id = ?", rawID).Scan(&rawStock)
	if productStock != 10 || rawStock != 20 {
		t.Fatalf("after delete product=%v raw=%v", productStock, rawStock)
	}
	var activeReserved float64
	models.DB.QueryRow(`SELECT COALESCE(SUM(quantity-consumed_quantity-released_quantity),0) FROM inventory_reservations WHERE order_item_id=? AND status='active'`, orderItemID).Scan(&activeReserved)
	if activeReserved != 3 {
		t.Fatalf("restored active reservation=%v want 3", activeReserved)
	}
}

func TestCreateOrderWithPackagingSelectionIntegration(t *testing.T) {
	dsn := os.Getenv("ORDER_SYSTEM_TEST_DSN")
	if dsn == "" {
		t.Skip("ORDER_SYSTEM_TEST_DSN not set")
	}
	models.InitDB(dsn)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	rawID, err := models.AddRawMaterialConfigured("下单彩盒"+suffix, "", "个", 0, 0, 2, models.MaterialCategoryPackaging, "", "", 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	productID64, err := models.AddProductWithConfig("下单包装产品"+suffix, "", "个", "裸包", 0, 10, 0, "", "")
	if err != nil {
		t.Fatal(err)
	}
	productID := int(productID64)
	if err := models.SaveProductPackagingOptions(productID, []models.PackagingOptionInput{{
		Name: "标准彩盒", Items: []models.PackagingBOMItem{{RawMaterialID: int(rawID), Quantity: 1}},
	}}); err != nil {
		t.Fatal(err)
	}
	options, err := models.GetProductPackagingOptions(productID)
	if err != nil || len(options) != 2 {
		t.Fatalf("load options: %v %#v", err, options)
	}
	box := options[1]
	var adminID int
	if err := models.DB.QueryRow("SELECT id FROM users WHERE role = 'admin' ORDER BY id ASC LIMIT 1").Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	token, err := createSession(adminID)
	if err != nil {
		t.Fatal(err)
	}
	orderNo := ""
	t.Cleanup(func() {
		if orderNo != "" {
			models.DB.Exec("DELETE FROM orders WHERE order_no = ?", orderNo)
		}
		models.DB.Exec("DELETE FROM products WHERE id = ?", productID)
		models.DB.Exec("DELETE FROM raw_materials WHERE id = ?", rawID)
	})

	payload := map[string]interface{}{
		"customer_name": "包装下单客户",
		"order_date":    time.Now().Format("2006-01-02"),
		"items": []map[string]interface{}{{
			"product_id": productID, "quantity": 2, "price": 10, "packaging_option_id": box.ID,
		}},
	}
	body, _ := json.Marshal(payload)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/orders", bytes.NewReader(body))
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: token})
	CreateOrder(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create order status=%d body=%s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID      int    `json:"id"`
		OrderNo string `json:"order_no"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	orderNo = created.OrderNo
	var optionID int
	var optionName string
	if err := models.DB.QueryRow("SELECT packaging_option_id, packaging_option_name FROM order_items WHERE order_id = ?", created.ID).Scan(&optionID, &optionName); err != nil {
		t.Fatal(err)
	}
	if optionID != box.ID || optionName != box.Name {
		t.Fatalf("order item packaging=%d/%q want %d/%q", optionID, optionName, box.ID, box.Name)
	}
	var orderItemID int
	models.DB.QueryRow("SELECT id FROM order_items WHERE order_id = ?", created.ID).Scan(&orderItemID)
	lines, err := models.GetOrderItemPackagingSnapshot(orderItemID)
	if err != nil || len(lines) != 1 || lines[0].RawMaterialID != int(rawID) || lines[0].PlannedQuantity != 2 {
		t.Fatalf("packaging snapshot=%#v err=%v", lines, err)
	}
	demand, err := models.PackagingDemandFromOpenOrders()
	if err != nil {
		t.Fatal(err)
	}
	if demand[int(rawID)] != 2 {
		t.Fatalf("packaging demand=%v want 2", demand[int(rawID)])
	}
}
