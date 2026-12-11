package models

import (
	"fmt"
	"testing"
)

func TestValidateRawMaterialBatchInputsNormalizesColors(t *testing.T) {
	inputs, err := validateRawMaterialBatchInputs([]RawMaterialCreateInput{
		{Name: "测试标签K", ColorCode: "k", ColorName: "黑色", ColorSlot: 6, Unit: "个"},
		{Name: "测试标签C", ColorCode: "C", ColorName: "青色", ColorSlot: 2, Unit: "个"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if inputs[0].ColorCode != "BK" || inputs[0].ColorSlot != 1 {
		t.Fatalf("black color not normalized: %#v", inputs[0])
	}
}

func TestValidateRawMaterialBatchInputsRejectsDuplicates(t *testing.T) {
	cases := []struct {
		name   string
		inputs []RawMaterialCreateInput
	}{
		{
			name: "duplicate name",
			inputs: []RawMaterialCreateInput{
				{Name: "重复标签", ColorCode: "BK"},
				{Name: "重复标签", ColorCode: "C"},
			},
		},
		{
			name: "duplicate color",
			inputs: []RawMaterialCreateInput{
				{Name: "标签A", ColorCode: "C"},
				{Name: "标签B", ColorCode: "c"},
			},
		},
	}
	for _, tc := range cases {
		if _, err := validateRawMaterialBatchInputs(tc.inputs); err == nil {
			t.Fatalf("%s: expected error", tc.name)
		}
	}
}

func TestValidateRawMaterialBatchInputsLimitsBatchSize(t *testing.T) {
	inputs := make([]RawMaterialCreateInput, 101)
	for i := range inputs {
		inputs[i] = RawMaterialCreateInput{Name: fmt.Sprintf("标签%d", i+1), ColorCode: fmt.Sprintf("C%d", i+1)}
	}
	if _, err := validateRawMaterialBatchInputs(inputs); err == nil {
		t.Fatal("expected batch size error")
	}
}
