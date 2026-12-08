package handlers

import (
	"net/http"
	"strconv"
	"strings"

	"order-system/models"
)

// SearchAPI 提供统一的多字段全文搜索接口。
func SearchAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	entity := strings.TrimSpace(r.URL.Query().Get("type"))
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if entity == "" {
		writeJSONError(w, http.StatusBadRequest, "缺少搜索类型")
		return
	}
	user := CurrentUser(r)
	perms := PermissionsFor(user)
	allowed := false
	switch entity {
	case "raw_material":
		allowed = perms[PermMaterialView] || perms[PermProductView]
	case "product":
		allowed = perms[PermProductView] || perms[PermOrderViewOwn] || perms[PermOrderViewAll]
	case "customer":
		allowed = perms[PermCustomerView]
	case "expense":
		allowed = perms[PermExpenseView]
	case "purchase_material":
		allowed = perms[PermPurchaseView]
	default:
		writeJSONError(w, http.StatusBadRequest, "不支持的搜索类型")
		return
	}
	if !allowed {
		writeJSONError(w, http.StatusForbidden, "没有搜索权限")
		return
	}
	results, err := models.SearchEntity(entity, query, limit)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, results)
}
