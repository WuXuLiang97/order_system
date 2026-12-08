package models

import (
	"os"
	"testing"
)

func TestSearchEntityIntegration(t *testing.T) {
	dsn := os.Getenv("ORDER_SYSTEM_TEST_DSN")
	if dsn == "" {
		t.Skip("ORDER_SYSTEM_TEST_DSN not set")
	}
	InitDB(dsn)
	for _, entity := range []string{"raw_material", "product", "order", "customer", "expense", "purchase_material"} {
		if _, err := SearchEntity(entity, "0", 5); err != nil {
			t.Fatalf("search %s failed: %v", entity, err)
		}
		if _, err := SearchEntity(entity, "004 瓶", 5); err != nil {
			t.Fatalf("multi-term search %s failed: %v", entity, err)
		}
	}
	results, err := SearchEntity("raw_material", "70ml 瓶", 50)
	if err != nil || len(results) == 0 {
		t.Fatalf("expected non-contiguous multi-term raw material match, results=%d err=%v", len(results), err)
	}
}
