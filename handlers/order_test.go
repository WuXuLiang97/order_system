package handlers

import (
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestNormalizeOrderCustomerAction(t *testing.T) {
	tests := []struct {
		name         string
		raw          string
		customerID   int
		saveAsDraft  bool
		canManage    bool
		wantAction   string
		wantStatus   int
		wantErrorMsg string
	}{
		{name: "selected customer defaults to link", customerID: 12, wantAction: orderCustomerActionLink},
		{name: "unlinked order defaults to none", canManage: true, wantAction: orderCustomerActionNone},
		{name: "create with permission", raw: "create", canManage: true, wantAction: orderCustomerActionCreate},
		{name: "create normalizes case and spaces", raw: "  CREATE ", canManage: true, wantAction: orderCustomerActionCreate},
		{name: "create without permission", raw: "create", canManage: false, wantStatus: http.StatusForbidden, wantErrorMsg: "当前账号没有新建客户档案权限"},
		{name: "create in draft", raw: "create", saveAsDraft: true, canManage: true, wantStatus: http.StatusBadRequest, wantErrorMsg: "保存草稿时不能同时创建客户档案"},
		{name: "create with linked customer", raw: "create", customerID: 8, canManage: true, wantStatus: http.StatusBadRequest, wantErrorMsg: "关联已有客户与新建客户档案不能同时选择"},
		{name: "link without customer", raw: "link", wantStatus: http.StatusBadRequest, wantErrorMsg: "关联已有客户时必须选择客户档案"},
		{name: "none with linked customer", raw: "none", customerID: 8, canManage: true, wantStatus: http.StatusBadRequest, wantErrorMsg: "仅提交订单时不能同时关联客户档案"},
		{name: "unknown action", raw: "merge", canManage: true, wantStatus: http.StatusBadRequest, wantErrorMsg: "客户档案操作方式不正确"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			action, status, message := normalizeOrderCustomerAction(tt.raw, tt.customerID, tt.saveAsDraft, tt.canManage)
			if action != tt.wantAction || status != tt.wantStatus || message != tt.wantErrorMsg {
				t.Fatalf("normalizeOrderCustomerAction(%q, %d, %v, %v) = (%q, %d, %q), want (%q, %d, %q)",
					tt.raw, tt.customerID, tt.saveAsDraft, tt.canManage,
					action, status, message, tt.wantAction, tt.wantStatus, tt.wantErrorMsg)
			}
		})
	}
}

func TestCustomerCurrencyAndTradeTermsNormalization(t *testing.T) {
	currencyCases := []struct {
		input string
		want  string
	}{
		{input: " usd ", want: "USD"},
		{input: "EUR", want: "EUR"},
		{input: "", want: defaultCurrency},
		{input: "XYZ", want: defaultCurrency},
	}
	for _, tt := range currencyCases {
		if got := customerCurrencyFromOrder(tt.input); got != tt.want {
			t.Fatalf("customerCurrencyFromOrder(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
	tradeCases := []struct {
		input string
		want  string
	}{
		{input: " fob ", want: "FOB"},
		{input: "DDP", want: "DDP"},
		{input: "", want: ""},
		{input: "UNKNOWN", want: ""},
	}
	for _, tt := range tradeCases {
		if got := customerTradeTermsFromOrder(tt.input); got != tt.want {
			t.Fatalf("customerTradeTermsFromOrder(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestCustomerPaymentTermsFromOrderSettlement(t *testing.T) {
	tests := []struct {
		name       string
		settlement string
		want       string
	}{
		{name: "empty falls back to current settlement", settlement: "", want: "现结"},
		{name: "cash maps to current settlement", settlement: "现付", want: "现结"},
		{name: "current settlement stays", settlement: "现结", want: "现结"},
		{name: "monthly term stays", settlement: "月结30天", want: "月结30天"},
		{name: "trade payment stays", settlement: "T/T", want: "T/T"},
		{name: "trimmed known term stays", settlement: " 到付 ", want: "到付"},
		{name: "custom settlement maps to other", settlement: "30%预付", want: "其他"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := customerPaymentTermsFromOrderSettlement(tt.settlement); got != tt.want {
				t.Fatalf("customerPaymentTermsFromOrderSettlement(%q) = %q, want %q", tt.settlement, got, tt.want)
			}
		})
	}
}

func TestOrderFormUsesSingleCustomerInputAndPrompt(t *testing.T) {
	content, err := os.ReadFile("../templates/order_form.html")
	if err != nil {
		t.Fatalf("read order form: %v", err)
	}
	html := string(content)
	if strings.Contains(html, "id=\"customerSearchInput\"") {
		t.Fatal("order form should not keep the duplicate customer search input")
	}
	for _, marker := range []string{
		"id=\"customerName\" list=\"customerAutocompleteOptions\"",
		"id=\"orderCustomerPromptModal\"",
		"data.customer_action = 'create'",
		"data.customer_action = 'none'",
		"canManageOrderCustomerProfiles()",
		"normalizeOrderCurrency(",
		"orderPaymentSettlementFromCustomer(",
		"setOrderDefaultOwner(",
		"resetOrderCustomerAutoFilledFields(",
	} {
		if !strings.Contains(html, marker) {
			t.Fatalf("order form missing expected customer profile marker %q", marker)
		}
	}
}
