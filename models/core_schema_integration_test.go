package models

import (
	"os"
	"testing"
)

func TestInitDBFromEmptyDatabaseIntegration(t *testing.T) {
	dsn := os.Getenv("ORDER_SYSTEM_TEST_DSN")
	if dsn == "" {
		t.Skip("ORDER_SYSTEM_TEST_DSN not set")
	}
	InitDB(dsn)
	required := []string{
		"products", "raw_materials", "product_bom", "orders", "order_items",
		"product_series", "ink_series", "product_outbound",
		"product_packaging_options", "product_packaging_bom_items", "order_item_packaging_snapshot",
		"stock_movements", "inventory_reservations", "purchase_orders", "purchase_materials", "expenses",
	}
	for _, table := range required {
		var count int
		if err := DB.QueryRow(`SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE() AND table_name = ?`, table).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 1 {
			t.Fatalf("required table %s was not created", table)
		}
	}
	if _, err := AddProductWithConfig("空库初始化测试产品", "", "个", "裸包", 0, 10, 0, "", ""); err != nil {
		t.Fatalf("product insert after empty init failed: %v", err)
	}
}
