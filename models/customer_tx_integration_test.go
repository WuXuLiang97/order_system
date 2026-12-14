package models

import (
	"fmt"
	"os"
	"testing"
	"time"
)

func TestAddCustomerTxIntegration(t *testing.T) {
	dsn := os.Getenv("ORDER_SYSTEM_TEST_DSN")
	if dsn == "" {
		t.Skip("ORDER_SYSTEM_TEST_DSN not set")
	}
	InitDB(dsn)
	tx, err := DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	suffix := time.Now().UnixNano()
	name := fmt.Sprintf("事务建档测试%d", suffix)
	id, code, err := AddCustomerTx(tx, Customer{
		Name:          name,
		Phone:         "13800000000",
		Address:       "测试地址",
		CountryRegion: "国内",
		Status:        "潜在客户",
		Currency:      "CNY",
		RiskLevel:     "低",
		OwnerUserID:   1,
	}, 1)
	if err != nil {
		tx.Rollback()
		t.Fatalf("AddCustomerTx: %v", err)
	}
	if id <= 0 || code == "" {
		tx.Rollback()
		t.Fatalf("expected customer id and code, got id=%d code=%q", id, code)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	var count int
	if err := DB.QueryRow("SELECT COUNT(*) FROM customers WHERE id = ?", id).Scan(&count); err != nil {
		t.Fatalf("verify rollback: %v", err)
	}
	if count != 0 {
		t.Fatalf("customer created inside rolled-back transaction should not persist, count=%d", count)
	}
}
