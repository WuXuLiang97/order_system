package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"order-system/models"
	"strconv"
	"strings"
	"time"
)

// 获取所有产品列表（含BOM标记）
func ListProducts(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	products, err := models.GetAllProducts()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// 为每个产品添加 has_bom 字段
	type ProductWithBOM struct {
		models.Product
		HasBOM           bool                     `json:"has_bom"`
		AllowedInkSeries []models.InkSeries       `json:"allowed_ink_series"`
		PackagingOptions []models.PackagingOption `json:"packaging_options"`
	}
	result := make([]ProductWithBOM, len(products))
	packagingByProduct, _ := models.GetAllActivePackagingOptionsByProduct()

	for i, p := range products {
		boms, err := models.GetBOMByProduct(p.ID)
		hasBOM := false
		if err == nil {
			hasBOM = len(boms) > 0
		}
		allowed, _ := models.GetProductSeriesAllowedInkSeries(p.ProductSeriesID)
		result[i] = ProductWithBOM{Product: p, HasBOM: hasBOM, AllowedInkSeries: allowed, PackagingOptions: packagingByProduct[p.ID]}
		if result[i].PackagingOptions == nil {
			result[i].PackagingOptions = []models.PackagingOption{}
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

// 获取单个产品信息（含BOM）
func GetProduct(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	idStr := r.URL.Query().Get("id")
	if idStr == "" {
		http.Error(w, "Missing id parameter", http.StatusBadRequest)
		return
	}

	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid id", http.StatusBadRequest)
		return
	}

	product, err := models.GetProductByID(id)
	if err != nil {
		http.Error(w, "Product not found", http.StatusNotFound)
		return
	}

	boms, err := models.GetBOMByProduct(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	allowed, _ := models.GetProductSeriesAllowedInkSeries(product.ProductSeriesID)
	packagingOptions, _ := models.GetProductPackagingOptions(id)
	if packagingOptions == nil {
		packagingOptions = []models.PackagingOption{}
	}
	result := struct {
		models.Product
		BOM              []models.ProductBOM      `json:"bom"`
		AllowedInkSeries []models.InkSeries       `json:"allowed_ink_series"`
		PackagingOptions []models.PackagingOption `json:"packaging_options"`
	}{
		Product:          *product,
		BOM:              boms,
		AllowedInkSeries: allowed,
		PackagingOptions: packagingOptions,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

// 添加产品（含BOM）
func AddProduct(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Name            string  `json:"name"`
		Spec            string  `json:"spec"`
		Unit            string  `json:"unit"`
		Packaging       string  `json:"packaging"`
		ProductSeriesID int     `json:"product_series_id"`
		ColorCode       string  `json:"color_code"`
		ColorName       string  `json:"color_name"`
		Stock           int     `json:"stock"`
		Price           float64 `json:"price"`
		BOM             []struct {
			RawMaterialID int     `json:"raw_material_id"`
			Quantity      float64 `json:"quantity"`
		} `json:"bom"`
		PackagingOptions []models.PackagingOptionInput `json:"packaging_options"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if req.Name == "" {
		http.Error(w, "Name is required", http.StatusBadRequest)
		return
	}
	if req.Stock < 0 {
		req.Stock = 0
	}
	if req.Price < 0 {
		req.Price = 0
	}
	rawMaterialIDs := make([]int, len(req.BOM))
	for i, item := range req.BOM {
		rawMaterialIDs[i] = item.RawMaterialID
	}
	if err := models.ValidateProductSpecificBOMInput(req.ProductSeriesID, req.ColorCode, rawMaterialIDs); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.PackagingOptions != nil {
		if err := models.ValidateProductPackagingOptionsInput(req.PackagingOptions); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}

	id, err := models.AddProductWithConfig(req.Name, req.Spec, req.Unit, req.Packaging, req.Stock, req.Price, req.ProductSeriesID, req.ColorCode, req.ColorName)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if req.PackagingOptions != nil {
		if err := models.SaveProductPackagingOptions(int(id), req.PackagingOptions); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}

	// 保存BOM（如果有）
	if len(req.BOM) > 0 {
		bomItems := make([]models.BOMItem, len(req.BOM))
		for i, b := range req.BOM {
			bomItems[i].RawMaterialID = b.RawMaterialID
			bomItems[i].Quantity = b.Quantity
		}
		if err := models.ReplaceBOM(int(id), bomItems); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"id":      id,
		"message": "Product added successfully",
	})
}

// 更新产品信息（含BOM）
func UpdateProduct(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut && r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		ID              int     `json:"id"`
		Name            string  `json:"name"`
		Spec            string  `json:"spec"`
		Unit            string  `json:"unit"`
		Packaging       string  `json:"packaging"`
		ProductSeriesID int     `json:"product_series_id"`
		ColorCode       string  `json:"color_code"`
		ColorName       string  `json:"color_name"`
		Price           float64 `json:"price"`
		BOM             []struct {
			RawMaterialID int     `json:"raw_material_id"`
			Quantity      float64 `json:"quantity"`
		} `json:"bom"`
		PackagingOptions []models.PackagingOptionInput `json:"packaging_options"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if req.ID <= 0 {
		http.Error(w, "Invalid ID", http.StatusBadRequest)
		return
	}
	if req.Name == "" {
		http.Error(w, "Name is required", http.StatusBadRequest)
		return
	}
	if req.Price < 0 {
		http.Error(w, "Price cannot be negative", http.StatusBadRequest)
		return
	}
	rawMaterialIDs := make([]int, len(req.BOM))
	for i, item := range req.BOM {
		rawMaterialIDs[i] = item.RawMaterialID
	}
	if err := models.ValidateProductSpecificBOMInput(req.ProductSeriesID, req.ColorCode, rawMaterialIDs); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.PackagingOptions != nil {
		if err := models.ValidateProductPackagingOptionsInput(req.PackagingOptions); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}

	err := models.UpdateProductWithConfig(req.ID, req.Name, req.Spec, req.Unit, req.Packaging, req.Price, req.ProductSeriesID, req.ColorCode, req.ColorName)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if req.PackagingOptions != nil {
		if err := models.SaveProductPackagingOptions(req.ID, req.PackagingOptions); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}

	// 更新BOM
	if len(req.BOM) > 0 {
		bomItems := make([]models.BOMItem, len(req.BOM))
		for i, b := range req.BOM {
			bomItems[i].RawMaterialID = b.RawMaterialID
			bomItems[i].Quantity = b.Quantity
		}
		if err := models.ReplaceBOM(req.ID, bomItems); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	} else {
		// 清空BOM
		if err := models.ReplaceBOM(req.ID, nil); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"message": "Product updated successfully",
	})
}

// 删除产品（级联删除BOM）
func DeleteProduct(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete && r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	idStr := r.URL.Query().Get("id")
	if idStr == "" {
		http.Error(w, "Missing id parameter", http.StatusBadRequest)
		return
	}

	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid id", http.StatusBadRequest)
		return
	}

	err = models.DeleteProduct(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"message": "Product deleted successfully",
	})
}

// productionItemRequest 描述一行生产入库明细。
type productionBOMRequest struct {
	RawMaterialID  int     `json:"raw_material_id"`
	ActualQuantity float64 `json:"actual_quantity"`
}

// productionItemRequest 描述一行生产入库明细。
type productionItemRequest struct {
	ProductID   int                    `json:"product_id"`
	OrderItemID int                    `json:"order_item_id"`
	InkSeriesID int                    `json:"ink_series_id"`
	Quantity    float64                `json:"quantity"`
	BOM         []productionBOMRequest `json:"bom"`
}

type productionBOMUsageView struct {
	RawMaterialID   int     `json:"raw_material_id"`
	PlannedQuantity float64 `json:"planned_quantity"`
	ActualQuantity  float64 `json:"actual_quantity"`
	UnitCost        float64 `json:"unit_cost"`
	TotalCost       float64 `json:"total_cost"`
}

// productionLineResult 返回单个产品的入库结果，用于批量汇总与前端展示。
type productionLineResult struct {
	ProductID    int                      `json:"product_id"`
	ProductName  string                   `json:"product_name"`
	OrderItemID  int                      `json:"order_item_id"`
	InkSeriesID  int                      `json:"ink_series_id"`
	Quantity     float64                  `json:"quantity"`
	MaterialCost float64                  `json:"material_cost"`
	UnitCost     float64                  `json:"unit_cost"`
	HasBOM       bool                     `json:"has_bom"`
	BOMUsage     []productionBOMUsageView `json:"bom_usage"`
}

type productionBOMLine struct {
	RawMaterialID int
	Quantity      float64
}

type productionMergeKey struct {
	ProductID   int
	OrderItemID int
	InkSeriesID int
}

func mergeProductionBOM(old, incoming []productionBOMRequest) []productionBOMRequest {
	byMaterial := make(map[int]float64)
	for _, item := range old {
		byMaterial[item.RawMaterialID] += item.ActualQuantity
	}
	for _, item := range incoming {
		byMaterial[item.RawMaterialID] += item.ActualQuantity
	}
	result := make([]productionBOMRequest, 0, len(byMaterial))
	for rawID, qty := range byMaterial {
		result = append(result, productionBOMRequest{RawMaterialID: rawID, ActualQuantity: qty})
	}
	return result
}

// normalizeProductionItems 合并同一产品、同一订单明细、同一墨水系列的行。
func normalizeProductionItems(items []productionItemRequest) ([]productionItemRequest, error) {
	if len(items) == 0 {
		return nil, fmt.Errorf("请至少填写一个入库产品")
	}
	merged := make([]productionItemRequest, 0, len(items))
	indexByKey := make(map[productionMergeKey]int)
	for _, item := range items {
		if item.ProductID <= 0 {
			return nil, fmt.Errorf("产品ID不正确")
		}
		if item.Quantity <= 0 {
			return nil, fmt.Errorf("生产数量必须大于0")
		}
		key := productionMergeKey{ProductID: item.ProductID, OrderItemID: item.OrderItemID, InkSeriesID: item.InkSeriesID}
		if idx, ok := indexByKey[key]; ok {
			merged[idx].Quantity += item.Quantity
			merged[idx].BOM = mergeProductionBOM(merged[idx].BOM, item.BOM)
			continue
		}
		indexByKey[key] = len(merged)
		merged = append(merged, item)
	}
	return merged, nil
}

func convertSnapshotToProductionLines(lines []models.OrderItemBOMLine) []productionBOMLine {
	result := make([]productionBOMLine, 0, len(lines))
	for _, line := range lines {
		result = append(result, productionBOMLine{RawMaterialID: line.RawMaterialID, Quantity: line.QuantityPerUnit})
	}
	return result
}

func resolveProductionBOMTx(tx *sql.Tx, item productionItemRequest) ([]productionBOMLine, int, int, error) {
	if item.OrderItemID > 0 {
		var orderID, orderProductID, inkSeriesID int
		var orderQuantity float64
		if err := tx.QueryRow(`SELECT order_id, product_id, quantity, ink_series_id FROM order_items WHERE id = ? FOR UPDATE`, item.OrderItemID).
			Scan(&orderID, &orderProductID, &orderQuantity, &inkSeriesID); err != nil {
			if err == sql.ErrNoRows {
				return nil, 0, 0, fmt.Errorf("订单明细不存在或已被删除")
			}
			return nil, 0, 0, err
		}
		if orderProductID != item.ProductID {
			return nil, 0, 0, fmt.Errorf("生产产品与订单明细不一致")
		}
		snapshot, err := models.GetOrderItemBOMSnapshotTx(tx, item.OrderItemID)
		if err != nil {
			return nil, 0, 0, err
		}
		if len(snapshot) > 0 {
			return convertSnapshotToProductionLines(snapshot), orderID, inkSeriesID, nil
		}
		lines, resolvedInkSeriesID, err := models.ResolveProductBOMTx(tx, item.ProductID, inkSeriesID)
		if err != nil {
			return nil, 0, 0, err
		}
		result := make([]productionBOMLine, 0, len(lines))
		for _, line := range lines {
			result = append(result, productionBOMLine{RawMaterialID: line.RawMaterialID, Quantity: line.Quantity})
		}
		return result, orderID, resolvedInkSeriesID, nil
	}

	lines, resolvedInkSeriesID, err := models.ResolveProductBOMTx(tx, item.ProductID, item.InkSeriesID)
	if err != nil {
		return nil, 0, 0, err
	}
	result := make([]productionBOMLine, 0, len(lines))
	for _, line := range lines {
		result = append(result, productionBOMLine{RawMaterialID: line.RawMaterialID, Quantity: line.Quantity})
	}
	return result, 0, resolvedInkSeriesID, nil
}

// produceOneProductTx 按订单 BOM 快照或默认 BOM 领料，并记录计划用量与实际用量。
func produceOneProductTx(tx *sql.Tx, item productionItemRequest, productionNo, batchNo, productionRemark string, occurredAt time.Time, userID int) (productionLineResult, error) {
	var result productionLineResult
	result.ProductID = item.ProductID
	result.OrderItemID = item.OrderItemID
	result.Quantity = item.Quantity

	var productName string
	if err := tx.QueryRow("SELECT name FROM products WHERE id = ? FOR UPDATE", item.ProductID).Scan(&productName); err != nil {
		if err == sql.ErrNoRows {
			return result, fmt.Errorf("产品不存在或已被删除")
		}
		return result, err
	}
	result.ProductName = productName

	boms, orderID, inkSeriesID, err := resolveProductionBOMTx(tx, item)
	if err != nil {
		return result, err
	}
	result.InkSeriesID = inkSeriesID
	result.HasBOM = len(boms) > 0

	actualByMaterial := make(map[int]float64)
	actualProvided := make(map[int]bool)
	for _, actual := range item.BOM {
		if actual.RawMaterialID <= 0 {
			return result, fmt.Errorf("实际领料原材料ID无效")
		}
		if actual.ActualQuantity < 0 {
			return result, fmt.Errorf("实际领料数量不能小于0")
		}
		actualByMaterial[actual.RawMaterialID] += actual.ActualQuantity
		actualProvided[actual.RawMaterialID] = true
	}

	materialCost := 0.0
	usageViews := make([]productionBOMUsageView, 0, len(boms))
	for _, bom := range boms {
		plannedQty := bom.Quantity * item.Quantity
		actualQty := plannedQty
		if actualProvided[bom.RawMaterialID] {
			actualQty = actualByMaterial[bom.RawMaterialID]
		}
		unitCost, totalCost := 0.0, 0.0
		if actualQty > 0 {
			movement, err := models.ApplyStockDeltaTx(tx, models.StockMovementInput{
				ItemType:        models.InventoryItemRawMaterial,
				ItemID:          bom.RawMaterialID,
				Quantity:        -actualQty,
				MovementType:    models.MovementProductionConsume,
				ReferenceType:   "production",
				ReferenceNo:     productionNo,
				OrderItemID:     item.OrderItemID,
				OccurredAt:      occurredAt,
				BatchNo:         batchNo,
				Remark:          productionRemark,
				CreatedByUserID: userID,
			})
			if err != nil {
				return result, fmt.Errorf("产品「%s」领料失败：%v", productName, err)
			}
			unitCost = movement.UnitCost
			totalCost = -movement.TotalCost
			materialCost += totalCost
		}
		if err := models.RecordProductionBOMUsageTx(tx, productionNo, orderID, item.OrderItemID, item.ProductID, bom.RawMaterialID, plannedQty, actualQty, unitCost, totalCost, userID); err != nil {
			return result, err
		}
		usageViews = append(usageViews, productionBOMUsageView{
			RawMaterialID: bom.RawMaterialID, PlannedQuantity: plannedQty,
			ActualQuantity: actualQty, UnitCost: unitCost, TotalCost: totalCost,
		})
	}
	for rawID, actualQty := range actualByMaterial {
		found := false
		for _, bom := range boms {
			if bom.RawMaterialID == rawID {
				found = true
				break
			}
		}
		if !found && actualQty > 0 {
			return result, fmt.Errorf("实际领料中包含订单 BOM 外的原材料 ID %d", rawID)
		}
	}

	unitCost := 0.0
	if item.Quantity > 0 {
		unitCost = materialCost / item.Quantity
	}
	if _, err := models.ApplyStockDeltaTx(tx, models.StockMovementInput{
		ItemType:        models.InventoryItemProduct,
		ItemID:          item.ProductID,
		Quantity:        item.Quantity,
		UnitCost:        unitCost,
		MovementType:    models.MovementProductionIn,
		ReferenceType:   "production",
		ReferenceNo:     productionNo,
		OrderItemID:     item.OrderItemID,
		OccurredAt:      occurredAt,
		BatchNo:         batchNo,
		Remark:          productionRemark,
		CreatedByUserID: userID,
	}); err != nil {
		return result, err
	}

	result.MaterialCost = materialCost
	result.UnitCost = unitCost
	result.BOMUsage = usageViews
	return result, nil
}

// ProduceProduct 生产入库：一次可提交多个产品，按实际领料成本扣原材料，
// 并把冻结的材料成本分别转入对应成品库存。所有明细在同一事务内完成，任一失败整单回滚。
func ProduceProduct(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		ProductID    int                     `json:"product_id"`
		Quantity     float64                 `json:"quantity"`
		Items        []productionItemRequest `json:"items"`
		BusinessDate string                  `json:"business_date"`
		BatchNo      string                  `json:"batch_no"`
		Remark       string                  `json:"remark"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// 兼容旧的单产品提交：没有 items 时用 product_id + quantity 组装一行。
	items := req.Items
	if len(items) == 0 && req.ProductID > 0 && req.Quantity > 0 {
		items = []productionItemRequest{{ProductID: req.ProductID, Quantity: req.Quantity}}
	}
	if len(items) == 0 {
		http.Error(w, "请至少填写一个入库产品", http.StatusBadRequest)
		return
	}

	merged, err := normalizeProductionItems(items)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	occurredAt, err := businessTimeFromDate(req.BusinessDate)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	productionNo := "SC" + time.Now().Format("20060102150405")
	batchNo := strings.TrimSpace(req.BatchNo)
	if batchNo == "" {
		batchNo = productionNo
	}
	remark := strings.TrimSpace(req.Remark)
	userID := 0
	if user := CurrentUser(r); user != nil {
		userID = user.ID
	}
	productionRemark := "生产完工入库"
	if remark != "" {
		productionRemark += "：" + remark
	}

	tx, err := models.DB.Begin()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	results := make([]productionLineResult, 0, len(merged))
	totalQuantity := 0.0
	totalMaterialCost := 0.0
	noBOMCount := 0
	for _, item := range merged {
		result, err := produceOneProductTx(tx, item, productionNo, batchNo, productionRemark, occurredAt, userID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if !result.HasBOM {
			noBOMCount++
		}
		results = append(results, result)
		totalQuantity += result.Quantity
		totalMaterialCost += result.MaterialCost
	}

	if err := tx.Commit(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	message := fmt.Sprintf("生产入库成功，共 %d 种产品，材料成本已冻结", len(results))
	if noBOMCount > 0 {
		message += fmt.Sprintf("（其中 %d 种无BOM，本次成本记为0）", noBOMCount)
	}

	payload := map[string]interface{}{
		"message":             message,
		"production_no":       productionNo,
		"batch_no":            batchNo,
		"items":               results,
		"total_quantity":      totalQuantity,
		"total_material_cost": totalMaterialCost,
	}
	// 兼容旧的单产品返回字段。
	if len(results) == 1 {
		payload["product_id"] = results[0].ProductID
		payload["quantity"] = results[0].Quantity
		payload["material_cost"] = results[0].MaterialCost
		payload["unit_cost"] = results[0].UnitCost
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(payload)
}
