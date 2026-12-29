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

func TestCreateOrderWithProductSpecificBOMIntegration(t *testing.T) {
	dsn := os.Getenv("ORDER_SYSTEM_TEST_DSN")
	if dsn == "" {
		t.Skip("ORDER_SYSTEM_TEST_DSN not set")
	}
	models.InitDB(dsn)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	rawID, err := models.AddRawMaterialConfigured("下单专属BOM材料"+suffix, "", "个", 100, 0, 1, models.MaterialCategoryAuxiliary, "", "", 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	productID64, err := models.AddProductWithConfig("下单专属BOM产品"+suffix, "", "个", "裸包", 0, 10, 0, "", "")
	if err != nil {
		t.Fatal(err)
	}
	productID := int(productID64)
	if err := models.ReplaceBOM(productID, []models.BOMItem{{RawMaterialID: int(rawID), Quantity: 1}}); err != nil {
		t.Fatal(err)
	}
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
		models.DB.Exec("DELETE FROM product_bom WHERE product_id = ?", productID)
		models.DB.Exec("DELETE FROM products WHERE id = ?", productID)
		models.DB.Exec("DELETE FROM raw_materials WHERE id = ?", rawID)
	})

	payload := map[string]interface{}{
		"customer_name": "专属BOM下单客户",
		"order_date":    time.Now().Format("2006-01-02"),
		"items": []map[string]interface{}{{
			"product_id": productID, "quantity": 2, "price": 10,
		}},
	}
	body, _ := json.Marshal(payload)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/orders", bytes.NewReader(body))
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: token})
	CreateOrder(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create order with product-specific BOM status=%d body=%s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID      int    `json:"id"`
		OrderNo string `json:"order_no"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	orderNo = created.OrderNo
	var orderItemID int
	if err := models.DB.QueryRow("SELECT id FROM order_items WHERE order_id = ?", created.ID).Scan(&orderItemID); err != nil {
		t.Fatal(err)
	}
	lines, err := models.GetOrderItemBOMSnapshot(orderItemID)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 || lines[0].RawMaterialID != int(rawID) || lines[0].PlannedQuantity != 2 {
		t.Fatalf("product-specific BOM snapshot=%#v", lines)
	}
}
