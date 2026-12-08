package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"order-system/models"
)

func writeJSON(w http.ResponseWriter, status int, value interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func ListProductSeriesAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	list, err := models.ListProductSeries()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func GetProductSeriesAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id, _ := strconv.Atoi(r.URL.Query().Get("id"))
	series, err := models.GetProductSeriesByID(id)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "产品系列不存在")
		return
	}
	writeJSON(w, http.StatusOK, series)
}

func CreateProductSeriesAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Code               string                      `json:"code"`
		Name               string                      `json:"name"`
		ColorCount         int                         `json:"color_count"`
		DefaultInkSeriesID int                         `json:"default_ink_series_id"`
		Colors             []models.ProductSeriesColor `json:"colors"`
		AllowedInkSeries   []int                       `json:"allowed_ink_series_ids"`
		Reason             string                      `json:"reason"`
		Unit               string                      `json:"unit"`
		Packaging          string                      `json:"packaging"`
		Price              float64                     `json:"price"`
		CreateProducts     *bool                       `json:"create_products"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	createProducts := true
	if req.CreateProducts != nil {
		createProducts = *req.CreateProducts
	}
	id, productIDs, err := models.CreateProductSeries(req.Code, req.Name, req.ColorCount, req.DefaultInkSeriesID, req.Colors, req.AllowedInkSeries, req.Unit, req.Packaging, req.Price, createProducts, requestUserID(r))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	message := "产品系列和颜色产品创建成功"
	if !createProducts {
		message = "产品系列创建成功，请绑定已有产品"
	}
	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"id":               id,
		"product_ids":      productIDs,
		"products_created": createProducts,
		"message":          message,
	})
}

func GetProductSeriesBOMAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id, _ := strconv.Atoi(r.URL.Query().Get("id"))
	if id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "产品系列ID无效")
		return
	}
	lines, err := models.GetProductSeriesCommonBOM(id)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, lines)
}
func ReplaceProductSeriesBOMAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut && r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ProductSeriesID int                   `json:"product_series_id"`
		Items           []models.BOMInputItem `json:"items"`
		Reason          string                `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.ProductSeriesID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "产品系列ID无效")
		return
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		reason = "保存产品系列公共 BOM"
	}
	if err := models.ReplaceProductSeriesCommonBOM(req.ProductSeriesID, req.Items, requestUserID(r), reason); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "产品系列公共 BOM 已保存"})
}

func ListInkSeriesAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	list, err := models.ListInkSeries()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func GetInkSeriesAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id, _ := strconv.Atoi(r.URL.Query().Get("id"))
	series, err := models.GetInkSeriesByID(id)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "墨水系列不存在")
		return
	}
	writeJSON(w, http.StatusOK, series)
}

func CreateInkSeriesAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Code     string                  `json:"code"`
		Name     string                  `json:"name"`
		Supplier string                  `json:"supplier"`
		Colors   []models.InkSeriesColor `json:"colors"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	id, err := models.CreateInkSeries(req.Code, req.Name, req.Supplier, req.Colors)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]interface{}{"id": id, "message": "墨水系列创建成功"})
}

func UpdateInkSeriesAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut && r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID       int                     `json:"id"`
		Code     string                  `json:"code"`
		Name     string                  `json:"name"`
		Supplier string                  `json:"supplier"`
		Status   int                     `json:"status"`
		Colors   []models.InkSeriesColor `json:"colors"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := models.UpdateInkSeries(req.ID, req.Code, req.Name, req.Supplier, req.Status, req.Colors); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "墨水系列已更新"})
}

func PreviewProductBOMAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	productID, _ := strconv.Atoi(r.URL.Query().Get("product_id"))
	inkSeriesID, _ := strconv.Atoi(r.URL.Query().Get("ink_series_id"))
	if productID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "产品ID无效")
		return
	}
	lines, resolvedInkSeriesID, err := models.ResolveProductBOMTx(models.DB, productID, inkSeriesID)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"product_id":    productID,
		"ink_series_id": resolvedInkSeriesID,
		"items":         lines,
	})
}

func GetProductInkBOMAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	productID, _ := strconv.Atoi(r.URL.Query().Get("product_id"))
	inkSeriesID, _ := strconv.Atoi(r.URL.Query().Get("ink_series_id"))
	if productID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "产品ID无效")
		return
	}
	result, err := models.GetProductInkBOM(productID, inkSeriesID)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func GetOrderItemBOMAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	orderItemID, _ := strconv.Atoi(r.URL.Query().Get("order_item_id"))
	if orderItemID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "订单明细ID无效")
		return
	}
	lines, err := models.GetOrderItemBOMSnapshot(orderItemID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, lines)
}

func BatchReplaceInkSeriesAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		SourceInkSeriesID int    `json:"source_ink_series_id"`
		TargetInkSeriesID int    `json:"target_ink_series_id"`
		Scope             string `json:"scope"`
		ProductSeriesID   int    `json:"product_series_id"`
		Reason            string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.SourceInkSeriesID <= 0 || req.TargetInkSeriesID <= 0 || req.SourceInkSeriesID == req.TargetInkSeriesID {
		writeJSONError(w, http.StatusBadRequest, "源墨水系列和目标墨水系列无效")
		return
	}
	if strings.TrimSpace(req.Reason) == "" {
		writeJSONError(w, http.StatusBadRequest, "请填写批量替换原因")
		return
	}
	result, err := models.BatchReplaceProductSeriesInkSeries(req.SourceInkSeriesID, req.TargetInkSeriesID, req.ProductSeriesID, req.Reason, requestUserID(r))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func UpdateProductSeriesAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut && r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID                 int                         `json:"id"`
		Code               string                      `json:"code"`
		Name               string                      `json:"name"`
		DefaultInkSeriesID int                         `json:"default_ink_series_id"`
		Status             int                         `json:"status"`
		Colors             []models.ProductSeriesColor `json:"colors"`
		AllowedInkSeries   []int                       `json:"allowed_ink_series_ids"`
		Reason             string                      `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		reason = "编辑产品系列"
	}
	if err := models.UpdateProductSeries(req.ID, req.Code, req.Name, req.DefaultInkSeriesID, req.Status, req.Colors, req.AllowedInkSeries, requestUserID(r), reason); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "产品系列已更新"})
}

func SetProductSeriesStatusAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID     int `json:"id"`
		Status int `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := models.SetProductSeriesStatus(req.ID, req.Status); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	message := "产品系列已启用"
	if req.Status == 0 {
		message = "产品系列已停用"
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": message})
}

func DeleteProductSeriesAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodDelete {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID int `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := models.DeleteProductSeries(req.ID); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "产品系列已删除"})
}

func SetInkSeriesStatusAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID     int `json:"id"`
		Status int `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := models.SetInkSeriesStatus(req.ID, req.Status); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	message := "墨水系列已启用"
	if req.Status == 0 {
		message = "墨水系列已停用"
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": message})
}

func DeleteInkSeriesAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodDelete {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID int `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := models.DeleteInkSeries(req.ID); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "墨水系列已删除"})
}

func requestUserID(r *http.Request) int {
	if user := CurrentUser(r); user != nil {
		return user.ID
	}
	return 0
}

func GetProductSeriesVersionsAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	seriesID, _ := strconv.Atoi(r.URL.Query().Get("product_series_id"))
	if seriesID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "产品系列ID无效")
		return
	}
	list, err := models.ListProductSeriesVersions(seriesID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func RollbackProductSeriesVersionAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		VersionID int    `json:"version_id"`
		Reason    string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := models.RollbackProductSeriesVersion(req.VersionID, requestUserID(r), req.Reason); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "已回滚产品系列 BOM 版本"})
}

func GetOrderItemBOMVersionsAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	orderItemID, _ := strconv.Atoi(r.URL.Query().Get("order_item_id"))
	if orderItemID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "订单明细ID无效")
		return
	}
	list, err := models.ListOrderItemBOMVersions(orderItemID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func PreviewOrderItemBOMRevisionAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		OrderItemID int                   `json:"order_item_id"`
		Items       []models.BOMInputItem `json:"items"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	diff, err := models.PreviewOrderItemBOMRevision(req.OrderItemID, req.Items)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"order_item_id": req.OrderItemID, "diff": diff})
}

func ReviseOrderItemBOMAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		OrderItemID int                   `json:"order_item_id"`
		Items       []models.BOMInputItem `json:"items"`
		Reason      string                `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	diff, err := models.ReviseOrderItemBOM(req.OrderItemID, req.Items, req.Reason, requestUserID(r), canManageFullBOMPermission(r))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"message":     "订单 BOM 已生成新版本",
		"demand_diff": diff,
	})
}

func canManageFullBOMPermission(r *http.Request) bool {
	user := CurrentUser(r)
	if user == nil {
		return false
	}
	if user.IsAdmin() {
		return true
	}
	perms := PermissionsFor(user)
	return perms[PermProductManage] || perms[PermMaterialManage]
}

func BindProductsToProductSeriesAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ProductSeriesID int                                  `json:"product_series_id"`
		Mappings        []models.ProductSeriesProductBinding `json:"mappings"`
		Reason          string                               `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := models.BindProductsToProductSeries(req.ProductSeriesID, req.Mappings, requestUserID(r)); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "已有产品已绑定到产品系列"})
}
