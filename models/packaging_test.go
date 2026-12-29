package models

import "testing"

func TestPackagingQuantityForShipment(t *testing.T) {
	cases := []struct {
		perUnit  float64
		shipment float64
		want     float64
	}{
		{1, 3, 3},
		{0.083333, 120, 9.99996},
		{2.5, 1.2345, 3.086},
	}
	for _, tc := range cases {
		got := packagingQuantityForShipment(tc.perUnit, tc.shipment)
		want := canonicalQty(tc.want)
		if got != want {
			t.Fatalf("packagingQuantityForShipment(%v,%v)=%v want %v", tc.perUnit, tc.shipment, got, want)
		}
	}
}
