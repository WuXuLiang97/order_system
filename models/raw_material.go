package models

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type RawMaterial struct {
	ID               int       `json:"id"`
	Name             string    `json:"name"`
	Spec             string    `json:"spec"`
	MaterialCategory string    `json:"material_category"`
	ColorCode        string    `json:"color_code"`
	ColorName        string    `json:"color_name"`
	ColorSlot        int       `json:"color_slot"`
	Stock            float64   `json:"stock"`
	ReservedStock    float64   `json:"reserved_stock"`
	AvailableStock   float64   `json:"available_stock"`
	Unit             string    `json:"unit"`
	MinStock         float64   `json:"min_stock"`
	Price            float64   `json:"price"`
	AvgCost          float64   `json:"avg_cost"`
	Images           []string  `json:"images"`
	CreatedAt        time.Time `json:"created_at"`
}

// RawMaterialCreateInput 是单条或批量创建原材料时使用的统一输入结构。
type RawMaterialCreateInput struct {
	Name             string
	Spec             string
	MaterialCategory string
	ColorCode        string
	ColorName        string
	ColorSlot        int
	Stock            float64
	Unit             string
	MinStock         float64
	Price            float64
	Images           []string
}

func encodeRawMaterialImages(images []string) (string, error) {
	if images == nil {
		images = []string{}
	}
	data, err := json.Marshal(images)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func parseRawMaterialImages(raw string) []string {
	if raw == "" {
		return []string{}
	}
	var images []string
	if err := json.Unmarshal([]byte(raw), &images); err != nil {
		return []string{}
	}
	if images == nil {
		return []string{}
	}
	return images
}

const rawMaterialSelect = `
	SELECT rm.id, rm.name, rm.spec, rm.material_category, rm.color_code, rm.color_name, rm.color_slot, rm.stock,
	       COALESCE(r.reserved, 0) AS reserved_stock,
	       rm.stock - COALESCE(r.reserved, 0) AS available_stock,
	       rm.unit, rm.min_stock, rm.price, rm.avg_cost,
	       COALESCE(rm.images, ''), rm.created_at
	FROM raw_materials rm
	LEFT JOIN (
		SELECT item_id, SUM(quantity - consumed_quantity - released_quantity) AS reserved
		FROM inventory_reservations
		WHERE item_type = 'raw_material' AND status = 'active'
		GROUP BY item_id
	) r ON r.item_id = rm.id`

func scanRawMaterial(scanner interface {
	Scan(dest ...interface{}) error
}) (*RawMaterial, error) {
	var m RawMaterial
	var imagesRaw string
	err := scanner.Scan(&m.ID, &m.Name, &m.Spec, &m.MaterialCategory, &m.ColorCode, &m.ColorName, &m.ColorSlot, &m.Stock, &m.ReservedStock, &m.AvailableStock,
		&m.Unit, &m.MinStock, &m.Price, &m.AvgCost, &imagesRaw, &m.CreatedAt)
	if err != nil {
		return nil, err
	}
	m.Images = parseRawMaterialImages(imagesRaw)
	return &m, nil
}

// 获取所有原材料
func GetAllRawMaterials() ([]RawMaterial, error) {
	rows, err := DB.Query(rawMaterialSelect + " ORDER BY rm.id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var materials []RawMaterial
	for rows.Next() {
		m, err := scanRawMaterial(rows)
		if err != nil {
			return nil, err
		}
		materials = append(materials, *m)
	}
	return materials, rows.Err()
}

// 根据ID获取原材料
func GetRawMaterialByID(id int) (*RawMaterial, error) {
	return scanRawMaterial(DB.QueryRow(rawMaterialSelect+" WHERE rm.id = ?", id))
}

// GetRawMaterialIdentityTx 在事务内读取原材料当前的名称、规格和单位，用于采购明细按ID同步。
func GetRawMaterialIdentityTx(tx *sql.Tx, id int) (string, string, string, error) {
	var name, spec, unit string
	err := tx.QueryRow(`
		SELECT name, COALESCE(spec, ''), COALESCE(unit, '')
		FROM raw_materials
		WHERE id = ?
	`, id).Scan(&name, &spec, &unit)
	return name, spec, unit, err
}

// AddRawMaterial 兼容原有调用，默认不包含图鉴图片。
func AddRawMaterial(name, spec, unit string, stock float64, minStock float64, price float64) (int64, error) {
	return AddRawMaterialWithImages(name, spec, unit, stock, minStock, price, nil)
}

// 添加原材料。初始库存写入期初流水。
func AddRawMaterialWithImages(name, spec, unit string, stock float64, minStock float64, price float64, images []string) (int64, error) {
	return AddRawMaterialConfigured(name, spec, unit, stock, minStock, price, MaterialCategoryOther, "", "", 0, images)
}

func normalizeRawMaterialCreateInput(input RawMaterialCreateInput) RawMaterialCreateInput {
	input.Name = strings.TrimSpace(input.Name)
	input.Spec = strings.TrimSpace(input.Spec)
	input.MaterialCategory = strings.TrimSpace(input.MaterialCategory)
	input.ColorCode = normalizeBlackColorCode(input.ColorCode, input.ColorName)
	input.ColorName = strings.TrimSpace(input.ColorName)
	input.Unit = strings.TrimSpace(input.Unit)
	if input.MaterialCategory == "" {
		input.MaterialCategory = MaterialCategoryOther
	}
	if input.Unit == "" {
		input.Unit = "个"
	}
	if isBlackColor(input.ColorCode, input.ColorName) {
		input.ColorSlot = 1
	}
	return input
}

func validateRawMaterialBatchInputs(inputs []RawMaterialCreateInput) ([]RawMaterialCreateInput, error) {
	if len(inputs) == 0 {
		return nil, fmt.Errorf("批量新增至少需要一条原材料")
	}
	if len(inputs) > 100 {
		return nil, fmt.Errorf("单次最多批量新增 100 条原材料")
	}
	normalized := make([]RawMaterialCreateInput, 0, len(inputs))
	seenNames := make(map[string]int)
	seenColors := make(map[string]int)
	for i, raw := range inputs {
		input := normalizeRawMaterialCreateInput(raw)
		if input.Name == "" {
			return nil, fmt.Errorf("第 %d 行名称不能为空", i+1)
		}
		if input.Stock < 0 {
			return nil, fmt.Errorf("第 %d 行库存不能为负数", i+1)
		}
		if input.MinStock < 0 {
			return nil, fmt.Errorf("第 %d 行最低库存不能为负数", i+1)
		}
		if input.Price < 0 {
			return nil, fmt.Errorf("第 %d 行单价不能为负数", i+1)
		}
		nameKey := strings.ToLower(input.Name) + "\x00" + strings.ToLower(input.Spec)
		if firstRow, exists := seenNames[nameKey]; exists {
			return nil, fmt.Errorf("第 %d 行与第 %d 行名称和规格重复", i+1, firstRow)
		}
		seenNames[nameKey] = i + 1
		if input.ColorCode != "" {
			colorKey := strings.ToUpper(input.ColorCode)
			if firstRow, exists := seenColors[colorKey]; exists {
				return nil, fmt.Errorf("第 %d 行与第 %d 行颜色代码重复", i+1, firstRow)
			}
			seenColors[colorKey] = i + 1
		}
		normalized = append(normalized, input)
	}
	return normalized, nil
}

func insertRawMaterialConfiguredTx(tx *sql.Tx, input RawMaterialCreateInput, referenceType string) (int64, error) {
	imagesJSON, err := encodeRawMaterialImages(input.Images)
	if err != nil {
		return 0, err
	}
	result, err := tx.Exec(`
		INSERT INTO raw_materials (name, spec, material_category, color_code, color_name, color_slot, stock, unit, min_stock, price, avg_cost, images)
		VALUES (?, ?, ?, ?, ?, ?, 0, ?, ?, ?, 0, ?)
	`, input.Name, input.Spec, input.MaterialCategory, input.ColorCode, input.ColorName, input.ColorSlot, input.Unit, input.MinStock, input.Price, imagesJSON)
	if err != nil {
		return 0, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	if input.Stock > 0 {
		if _, err := ApplyStockDeltaTx(tx, StockMovementInput{
			ItemType:      InventoryItemRawMaterial,
			ItemID:        int(id),
			Quantity:      input.Stock,
			UnitCost:      input.Price,
			MovementType:  MovementOpening,
			ReferenceType: referenceType,
			ReferenceID:   id,
			Remark:        "新建原材料期初库存",
		}); err != nil {
			return 0, err
		}
	}
	return id, nil
}

// AddRawMaterialConfigured 保存原材料的分类、颜色属性和图鉴。
func AddRawMaterialConfigured(name, spec, unit string, stock float64, minStock float64, price float64, category, colorCode, colorName string, colorSlot int, images []string) (int64, error) {
	input := normalizeRawMaterialCreateInput(RawMaterialCreateInput{
		Name: name, Spec: spec, Unit: unit, Stock: stock, MinStock: minStock, Price: price,
		MaterialCategory: category, ColorCode: colorCode, ColorName: colorName, ColorSlot: colorSlot, Images: images,
	})
	if input.Name == "" {
		return 0, fmt.Errorf("原材料名称不能为空")
	}
	tx, err := DB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	id, err := insertRawMaterialConfiguredTx(tx, input, "raw_material_create")
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

// AddRawMaterialsConfigured 在同一事务中批量创建原材料，任意一条失败则全部回滚。
func AddRawMaterialsConfigured(inputs []RawMaterialCreateInput) ([]int64, error) {
	normalized, err := validateRawMaterialBatchInputs(inputs)
	if err != nil {
		return nil, err
	}
	tx, err := DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	ids := make([]int64, 0, len(normalized))
	for i, input := range normalized {
		var existing int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM raw_materials WHERE name = ? AND spec = ?`, input.Name, input.Spec).Scan(&existing); err != nil {
			return nil, err
		}
		if existing > 0 {
			return nil, fmt.Errorf("第 %d 行原材料「%s」已存在相同名称和规格", i+1, input.Name)
		}
		id, err := insertRawMaterialConfiguredTx(tx, input, "raw_material_batch_create")
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return ids, nil
}

// UpdateRawMaterial 兼容原有调用，不包含图鉴参数。
func UpdateRawMaterial(id int, name, spec, unit string, stock float64, minStock float64, price float64) error {
	return UpdateRawMaterialWithImages(id, name, spec, unit, stock, minStock, price, nil)
}

// 更新原材料资料。库存不属于资料字段，必须通过入库、出库、生产领料或盘点改变。
func UpdateRawMaterialWithImages(id int, name, spec, unit string, _ float64, minStock float64, price float64, images []string) error {
	return UpdateRawMaterialConfigured(id, name, spec, unit, minStock, price, MaterialCategoryOther, "", "", 0, images)
}

// UpdateRawMaterialConfigured 更新原材料资料和颜色属性，库存仍只能通过库存动作改变。
func UpdateRawMaterialConfigured(id int, name, spec, unit string, minStock float64, price float64, category, colorCode, colorName string, colorSlot int, images []string) error {
	colorCode = normalizeBlackColorCode(colorCode, colorName)
	if isBlackColor(colorCode, colorName) {
		colorSlot = 1
	}
	if category == "" {
		category = MaterialCategoryOther
	}
	imagesJSON, err := encodeRawMaterialImages(images)
	if err != nil {
		return err
	}
	tx, err := DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`
		UPDATE raw_materials
		SET name = ?, spec = ?, material_category = ?, color_code = ?, color_name = ?, color_slot = ?,
		    unit = ?, min_stock = ?, price = ?, images = ?
		WHERE id = ?
	`, name, spec, category, colorCode, colorName, colorSlot, unit, minStock, price, imagesJSON, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`
		UPDATE purchase_materials
		SET material_name = ?, spec = ?, unit = ?
		WHERE raw_material_id = ?
	`, name, spec, unit, id); err != nil {
		return err
	}
	return tx.Commit()
}

type RawMaterialMovementInput struct {
	ID              int
	Quantity        float64
	UnitCost        *float64
	OccurredAt      time.Time
	BatchNo         string
	Remark          string
	CreatedByUserID int
}

// RecordRawMaterialMovement 记录带业务日期、来源、成本和经办人的手工出入库。
func RecordRawMaterialMovement(input RawMaterialMovementInput) (StockMovementResult, error) {
	var result StockMovementResult
	if input.ID <= 0 {
		return result, fmt.Errorf("原材料ID无效")
	}
	if input.Quantity == 0 {
		return result, fmt.Errorf("库存变动数量不能为0")
	}
	var price, avgCost float64
	if err := DB.QueryRow("SELECT price, avg_cost FROM raw_materials WHERE id = ?", input.ID).Scan(&price, &avgCost); err != nil {
		return result, err
	}
	if price <= 0 {
		price = avgCost
	}
	movingOut := input.Quantity < 0
	unitCost := price
	overrideUnitCost := false
	if input.UnitCost != nil {
		unitCost = *input.UnitCost
		overrideUnitCost = true
	}
	if movingOut {
		unitCost = avgCost
		overrideUnitCost = false
	}
	movementType := MovementManualIn
	if movingOut {
		movementType = MovementManualOut
	}
	remark := strings.TrimSpace(input.Remark)
	if remark == "" {
		if movingOut {
			remark = "原材料手工出库"
		} else {
			remark = "原材料手工入库"
		}
	}
	tx, err := DB.Begin()
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	result, err = ApplyStockDeltaTx(tx, StockMovementInput{
		ItemType:         InventoryItemRawMaterial,
		ItemID:           input.ID,
		Quantity:         input.Quantity,
		UnitCost:         unitCost,
		MovementType:     movementType,
		ReferenceType:    "manual",
		ReferenceID:      int64(input.ID),
		OccurredAt:       input.OccurredAt,
		BatchNo:          strings.TrimSpace(input.BatchNo),
		Remark:           remark,
		OverrideUnitCost: overrideUnitCost,
		CreatedByUserID:  input.CreatedByUserID,
	})
	if err != nil {
		return result, err
	}
	if err := tx.Commit(); err != nil {
		return result, err
	}
	return result, nil
}

// UpdateRawMaterialStock 保留旧调用入口，默认由系统时间与当前用户上下文之外调用。
func UpdateRawMaterialStock(id int, quantity float64) error {
	_, err := RecordRawMaterialMovement(RawMaterialMovementInput{
		ID: id, Quantity: quantity, OccurredAt: time.Now(),
	})
	return err
}

// 删除原材料
func DeleteRawMaterial(id int) error {
	_, err := DB.Exec("DELETE FROM raw_materials WHERE id = ?", id)
	return err
}

// 获取低库存原材料（按可用库存预警）。
func GetLowStockMaterials() ([]RawMaterial, error) {
	rows, err := DB.Query(rawMaterialSelect + `
		WHERE rm.stock - COALESCE(r.reserved, 0) <= rm.min_stock
		ORDER BY rm.stock - COALESCE(r.reserved, 0) ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var materials []RawMaterial
	for rows.Next() {
		m, err := scanRawMaterial(rows)
		if err != nil {
			return nil, err
		}
		materials = append(materials, *m)
	}
	return materials, rows.Err()
}
