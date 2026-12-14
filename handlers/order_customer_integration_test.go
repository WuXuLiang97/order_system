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

func TestCreateOrderWithCustomerProfileIntegration(t *testing.T) {
	dsn := os.Getenv("ORDER_SYSTEM_TEST_DSN")
	if dsn == "" {
		t.Skip("ORDER_SYSTEM_TEST_DSN not set")
	}
	models.InitDB(dsn)

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	userID, err := models.CreateUser("codex_customer_"+suffix, "x", "客户建档测试", models.RoleAdmin)
	if err != nil {
		t.Fatalf("create test user: %v", err)
	}
	t.Cleanup(func() {
		models.DB.Exec("DELETE FROM users WHERE id = ?", userID)
	})

	res, err := models.DB.Exec(
		"INSERT INTO products (name, spec, unit, packaging, stock, avg_cost, price) VALUES (?, '', '个', '', 10, 0, 10.00)",
		"客户建档测试产品"+suffix,
	)
	if err != nil {
		t.Fatalf("create test product: %v", err)
	}
	productID, _ := res.LastInsertId()
	t.Cleanup(func() {
		models.DB.Exec("DELETE FROM products WHERE id = ?", productID)
	})

	token, err := createSession(int(userID))
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	var cleanupOrderIDs []int
	var cleanupCustomerIDs []int
	t.Cleanup(func() {
		for _, orderID := range cleanupOrderIDs {
			models.DB.Exec("DELETE FROM order_item_bom_versions WHERE order_id = ?", orderID)
			models.DB.Exec("DELETE FROM order_item_bom_snapshot WHERE order_id = ?", orderID)
			models.DB.Exec("DELETE FROM order_bom_snapshot WHERE order_id = ?", orderID)
			models.DB.Exec("DELETE FROM inventory_reservations WHERE order_id = ?", orderID)
			models.DB.Exec("DELETE FROM order_items WHERE order_id = ?", orderID)
			models.DB.Exec("DELETE FROM orders WHERE id = ?", orderID)
		}
		for _, customerID := range cleanupCustomerIDs {
			models.DB.Exec("DELETE FROM customers WHERE id = ?", customerID)
		}
	})

	postOrder := func(payload map[string]interface{}) *httptest.ResponseRecorder {
		t.Helper()
		body, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal order payload: %v", err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/orders", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: token})
		rec := httptest.NewRecorder()
		CreateOrder(rec, req)
		return rec
	}

	newOrderPayload := func(name, phone, action string) map[string]interface{} {
		return map[string]interface{}{
			"save_as_draft":          false,
			"customer_name":          name,
			"customer_phone":         phone,
			"customer_address":       "测试收货地址" + suffix,
			"region":                 "测试地区",
			"customer_action":        action,
			"order_date":             time.Now().Format("2006-01-02"),
			"payment_settlement":     "月结30天",
			"freight_payment":        "现付",
			"freight_recovery":       "可回收",
			"transport_method":       "物流",
			"currency":               "USD",
			"trade_terms":            "FOB",
			"shipping_mark":          "测试唛头" + suffix,
			"payment_status":         0,
			"logistics_days":         0,
			"expected_shipping_date": "",
			"customer_required_date": "",
			"items": []map[string]interface{}{{
				"product_id": productID,
				"quantity":   1,
				"price":      12.50,
			}},
		}
	}

	t.Run("create profile and link order atomically", func(t *testing.T) {
		name := "新建档案客户" + suffix
		phone := "138" + suffix[len(suffix)-8:]
		rec := postOrder(newOrderPayload(name, phone, orderCustomerActionCreate))
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}
		var response struct {
			ID              int    `json:"id"`
			CustomerID      int    `json:"customer_id"`
			CustomerCreated bool   `json:"customer_created"`
			CustomerCode    string `json:"customer_code"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if response.ID <= 0 || response.CustomerID <= 0 || !response.CustomerCreated || response.CustomerCode == "" {
			t.Fatalf("unexpected response: %+v", response)
		}
		cleanupOrderIDs = append(cleanupOrderIDs, response.ID)
		cleanupCustomerIDs = append(cleanupCustomerIDs, response.CustomerID)

		var linkedCustomerID, orderOwnerID int
		var orderName, orderPhone, orderAddress, orderRegion, orderCurrency, orderTradeTerms, orderShippingMark, orderSettlement string
		if err := models.DB.QueryRow(
			"SELECT customer_id, customer_name, customer_phone, customer_address, region, currency, trade_terms, shipping_mark, payment_settlement, owner_user_id FROM orders WHERE id = ?",
			response.ID,
		).Scan(&linkedCustomerID, &orderName, &orderPhone, &orderAddress, &orderRegion, &orderCurrency, &orderTradeTerms, &orderShippingMark, &orderSettlement, &orderOwnerID); err != nil {
			t.Fatalf("load created order: %v", err)
		}
		if linkedCustomerID != response.CustomerID || orderName != name || orderPhone != phone || orderAddress != "测试收货地址"+suffix || orderRegion != "测试地区" ||
			orderCurrency != "USD" || orderTradeTerms != "FOB" || orderShippingMark != "测试唛头"+suffix || orderSettlement != "月结30天" || orderOwnerID != int(userID) {
			t.Fatalf("order snapshot mismatch: id=%d name=%q phone=%q address=%q region=%q currency=%q trade=%q mark=%q settlement=%q owner=%d",
				linkedCustomerID, orderName, orderPhone, orderAddress, orderRegion, orderCurrency, orderTradeTerms, orderShippingMark, orderSettlement, orderOwnerID)
		}

		var customerName, customerPhone, customerAddress, customerRegion, customerCurrency, customerPaymentTerms, customerTradeTerms, customerShippingMark string
		var ownerUserID, createdByUserID int
		if err := models.DB.QueryRow(
			"SELECT name, phone, address, country_region, currency, payment_terms, trade_terms, shipping_mark, owner_user_id, created_by_user_id FROM customers WHERE id = ?",
			response.CustomerID,
		).Scan(&customerName, &customerPhone, &customerAddress, &customerRegion, &customerCurrency, &customerPaymentTerms, &customerTradeTerms, &customerShippingMark, &ownerUserID, &createdByUserID); err != nil {
			t.Fatalf("load created customer: %v", err)
		}
		if customerName != name || customerPhone != phone || customerAddress != "测试收货地址"+suffix || customerRegion != "测试地区" ||
			customerCurrency != "USD" || customerPaymentTerms != "月结30天" || customerTradeTerms != "FOB" || customerShippingMark != "测试唛头"+suffix ||
			ownerUserID != int(userID) || createdByUserID != int(userID) {
			t.Fatalf("customer profile mismatch: name=%q phone=%q address=%q region=%q currency=%q payment=%q trade=%q mark=%q owner=%d created_by=%d",
				customerName, customerPhone, customerAddress, customerRegion, customerCurrency, customerPaymentTerms, customerTradeTerms, customerShippingMark, ownerUserID, createdByUserID)
		}
	})

	t.Run("skip profile and keep order snapshot only", func(t *testing.T) {
		name := "不建档客户" + suffix
		rec := postOrder(newOrderPayload(name, "139"+suffix[len(suffix)-8:], orderCustomerActionNone))
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}
		var response struct {
			ID              int  `json:"id"`
			CustomerID      int  `json:"customer_id"`
			CustomerCreated bool `json:"customer_created"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if response.ID <= 0 || response.CustomerID != 0 || response.CustomerCreated {
			t.Fatalf("unexpected response: %+v", response)
		}
		cleanupOrderIDs = append(cleanupOrderIDs, response.ID)

		var count int
		if err := models.DB.QueryRow("SELECT COUNT(*) FROM customers WHERE name = ?", name).Scan(&count); err != nil {
			t.Fatalf("count customers: %v", err)
		}
		if count != 0 {
			t.Fatalf("expected no customer profile, got %d", count)
		}
		var orderCustomerID int
		if err := models.DB.QueryRow("SELECT customer_id FROM orders WHERE id = ?", response.ID).Scan(&orderCustomerID); err != nil {
			t.Fatalf("load order: %v", err)
		}
		if orderCustomerID != 0 {
			t.Fatalf("expected order customer_id 0, got %d", orderCustomerID)
		}

		updatedPhone := "137" + suffix[len(suffix)-8:]
		updatedAddress := "编辑后的收货地址" + suffix
		updatePayload := newOrderPayload(name, updatedPhone, orderCustomerActionNone)
		updatePayload["id"] = response.ID
		updatePayload["customer_address"] = updatedAddress
		body, err := json.Marshal(updatePayload)
		if err != nil {
			t.Fatalf("marshal update payload: %v", err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/orders/update", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: token})
		updateRec := httptest.NewRecorder()
		UpdateOrder(updateRec, req)
		if updateRec.Code != http.StatusOK {
			t.Fatalf("expected 200 updating order, got %d: %s", updateRec.Code, updateRec.Body.String())
		}
		var savedPhone, savedAddress string
		if err := models.DB.QueryRow("SELECT customer_phone, customer_address FROM orders WHERE id = ?", response.ID).Scan(&savedPhone, &savedAddress); err != nil {
			t.Fatalf("load updated order: %v", err)
		}
		if savedPhone != updatedPhone || savedAddress != updatedAddress {
			t.Fatalf("expected updated snapshot phone/address, got phone=%q address=%q", savedPhone, savedAddress)
		}
	})
}
