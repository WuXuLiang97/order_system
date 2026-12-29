package models

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

const defaultBarePackagingName = "裸包"

type PackagingBOMItem struct {
	ID              int     `json:"id,omitempty"`
	RawMaterialID   int     `json:"raw_material_id"`
	RawMaterialName string  `json:"raw_material_name"`
	Spec            string  `json:"spec"`
	Unit            string  `json:"unit"`
	Quantity        float64 `json:"quantity"`
}

type PackagingOption struct {
	ID        int                `json:"id"`
	ProductID int                `json:"product_id"`
	Name      string             `json:"name"`
	IsBare    bool               `json:"is_bare"`
	IsDefault bool               `json:"is_default"`
	Status    int                `json:"status"`
	SortOrder int                `json:"sort_order"`
	Items     []PackagingBOMItem `json:"items"`
}

type PackagingOptionInput struct {
	ID    int                `json:"id"`
	Name  string             `json:"name"`
	Items []PackagingBOMItem `json:"items"`
}

type OrderItemPackagingLine struct {
	ID                int     `json:"id"`
	OrderID           int     `json:"order_id"`
	OrderItemID       int     `json:"order_item_id"`
	ProductID         int     `json:"product_id"`
	PackagingOptionID int     `json:"packaging_option_id"`
	PackagingName     string  `json:"packaging_option_name"`
	RawMaterialID     int     `json:"raw_material_id"`
	RawMaterialName   string  `json:"raw_material_name"`
	Spec              string  `json:"spec"`
	Unit              string  `json:"unit"`
	QuantityPerUnit   float64 `json:"quantity_per_unit"`
	PlannedQuantity   float64 `json:"planned_quantity"`
}

type packagingExecer interface {
	Exec(query string, args ...interface{}) (sql.Result, error)
}

// EnsurePackagingTables 创建成品包装方案、包装 BOM 和订单包装快照。
// 包装 BOM 与生产 BOM 分离：裸包成品按生产 BOM 入库，彩盒等包装材料仅在订单包装/出库时扣减。
func EnsurePackagingTables() error {
	columns := []struct {
		table      string
		column     string
		definition string
	}{
		{"order_items", "packaging_option_id", "INT NOT NULL DEFAULT 0 COMMENT '订单选用的包装方案ID'"},
		{"order_items", "packaging_option_name", "VARCHAR(100) NOT NULL DEFAULT '' COMMENT '订单包装方案名称快照'"},
	}
	for _, col := range columns {
		if err := ensureColumn(col.table, col.column, col.definition); err != nil {
			return err
		}
	}

	statements := []string{
		`CREATE TABLE IF NOT EXISTS product_packaging_options (
			id INT AUTO_INCREMENT PRIMARY KEY,
			product_id INT NOT NULL,
			name VARCHAR(100) NOT NULL,
			is_bare TINYINT NOT NULL DEFAULT 0,
			is_default TINYINT NOT NULL DEFAULT 0,
			status TINYINT NOT NULL DEFAULT 1,
			sort_order INT NOT NULL DEFAULT 0,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			KEY idx_product_packaging_product (product_id, status),
			CONSTRAINT fk_product_packaging_product FOREIGN KEY (product_id) REFERENCES products(id) ON DELETE CASCADE
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='成品可选包装方案'`,
		`CREATE TABLE IF NOT EXISTS product_packaging_bom_items (
			id INT AUTO_INCREMENT PRIMARY KEY,
			packaging_option_id INT NOT NULL,
			raw_material_id INT NOT NULL,
			quantity DECIMAL(14,6) NOT NULL DEFAULT 0,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE KEY uniq_packaging_bom_material (packaging_option_id, raw_material_id),
			KEY idx_packaging_bom_material (raw_material_id),
			CONSTRAINT fk_packaging_bom_option FOREIGN KEY (packaging_option_id) REFERENCES product_packaging_options(id) ON DELETE CASCADE,
			CONSTRAINT fk_packaging_bom_raw FOREIGN KEY (raw_material_id) REFERENCES raw_materials(id) ON DELETE CASCADE
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='成品包装方案BOM明细'`,
		`CREATE TABLE IF NOT EXISTS order_item_packaging_snapshot (
			id BIGINT AUTO_INCREMENT PRIMARY KEY,
			order_id INT NOT NULL,
			order_item_id INT NOT NULL,
			product_id INT NOT NULL,
			packaging_option_id INT NOT NULL DEFAULT 0,
			packaging_option_name VARCHAR(100) NOT NULL DEFAULT '',
			raw_material_id INT NOT NULL,
			quantity_per_unit DECIMAL(14,6) NOT NULL DEFAULT 0,
			planned_quantity DECIMAL(14,3) NOT NULL DEFAULT 0,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE KEY uniq_order_item_packaging_material (order_item_id, raw_material_id),
			KEY idx_order_packaging_order (order_id),
			KEY idx_order_packaging_item (order_item_id),
			CONSTRAINT fk_order_packaging_order FOREIGN KEY (order_id) REFERENCES orders(id) ON DELETE CASCADE,
			CONSTRAINT fk_order_packaging_item FOREIGN KEY (order_item_id) REFERENCES order_items(id) ON DELETE CASCADE,
			CONSTRAINT fk_order_packaging_product FOREIGN KEY (product_id) REFERENCES products(id) ON DELETE CASCADE,
			CONSTRAINT fk_order_packaging_raw FOREIGN KEY (raw_material_id) REFERENCES raw_materials(id) ON DELETE CASCADE
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='订单明细包装BOM快照'`,
	}
	for _, statement := range statements {
		if _, err := DB.Exec(statement); err != nil {
			return err
		}
	}

	// 所有存量产品默认视为裸包；历史订单不自动回填包装选择，保持原业务含义。
	if _, err := DB.Exec(`INSERT INTO product_packaging_options
		(product_id, name, is_bare, is_default, status, sort_order)
		SELECT p.id, ?, 1, 1, 1, 0
		FROM products p
		WHERE NOT EXISTS (
			SELECT 1 FROM product_packaging_options po WHERE po.product_id = p.id AND po.is_bare = 1
		)`, defaultBarePackagingName); err != nil {
		return err
	}
	_, err := DB.Exec(`UPDATE product_packaging_options
		SET name = ?, is_default = 1, status = 1
		WHERE is_bare = 1`, defaultBarePackagingName)
	return err
}

func ensureBarePackagingOptionForProduct(q packagingExecer, productID int) error {
	if productID <= 0 {
		return fmt.Errorf("产品ID无效")
	}
	_, err := q.Exec(`INSERT INTO product_packaging_options
		(product_id, name, is_bare, is_default, status, sort_order)
		SELECT ?, ?, 1, 1, 1, 0
		WHERE NOT EXISTS (
			SELECT 1 FROM product_packaging_options WHERE product_id = ? AND is_bare = 1
		)`, productID, defaultBarePackagingName, productID)
	return err
}

func getPackagingOptions(where string, args ...interface{}) ([]PackagingOption, error) {
	rows, err := DB.Query(`SELECT id, product_id, name, is_bare, is_default, status, sort_order
		FROM product_packaging_options po
		WHERE `+where+`
		ORDER BY po.product_id ASC, po.is_bare DESC, po.sort_order ASC, po.id ASC`, args...)
	if err != nil {
		return nil, err
	}
	options := []PackagingOption{}
	byID := make(map[int]int)
	for rows.Next() {
		var option PackagingOption
		var bare, def int
		if err := rows.Scan(&option.ID, &option.ProductID, &option.Name, &bare, &def, &option.Status, &option.SortOrder); err != nil {
			rows.Close()
			return nil, err
		}
		option.IsBare = bare == 1
		option.IsDefault = def == 1
		option.Items = []PackagingBOMItem{}
		byID[option.ID] = len(options)
		options = append(options, option)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if len(options) == 0 {
		return options, nil
	}

	itemRows, err := DB.Query(`SELECT pbi.id, pbi.packaging_option_id, pbi.raw_material_id,
		rm.name, COALESCE(rm.spec, ''), COALESCE(rm.unit, ''), pbi.quantity
		FROM product_packaging_bom_items pbi
		JOIN product_packaging_options po ON po.id = pbi.packaging_option_id
		JOIN raw_materials rm ON rm.id = pbi.raw_material_id
		WHERE `+where+`
		ORDER BY pbi.packaging_option_id ASC, pbi.id ASC`, args...)
	if err != nil {
		return nil, err
	}
	defer itemRows.Close()
	for itemRows.Next() {
		var optionID int
		var item PackagingBOMItem
		if err := itemRows.Scan(&item.ID, &optionID, &item.RawMaterialID, &item.RawMaterialName,
			&item.Spec, &item.Unit, &item.Quantity); err != nil {
			return nil, err
		}
		if idx, ok := byID[optionID]; ok {
			options[idx].Items = append(options[idx].Items, item)
		}
	}
	return options, itemRows.Err()
}

func GetProductPackagingOptions(productID int) ([]PackagingOption, error) {
	if productID <= 0 {
		return []PackagingOption{}, nil
	}
	return getPackagingOptions("po.product_id = ? AND po.status = 1", productID)
}

func GetAllActivePackagingOptionsByProduct() (map[int][]PackagingOption, error) {
	options, err := getPackagingOptions("po.status = 1")
	if err != nil {
		return nil, err
	}
	result := make(map[int][]PackagingOption)
	for _, option := range options {
		result[option.ProductID] = append(result[option.ProductID], option)
	}
	return result, nil
}

func validatePackagingOptions(q queryer, inputs []PackagingOptionInput) error {
	names := make(map[string]bool)
	for index, input := range inputs {
		name := strings.TrimSpace(input.Name)
		if name == "" {
			return fmt.Errorf("第 %d 个包装方案缺少名称", index+1)
		}
		if name == defaultBarePackagingName {
			return fmt.Errorf("“%s”是系统保留的裸包方案，不能重复新增", defaultBarePackagingName)
		}
		if names[name] {
			return fmt.Errorf("包装方案名称「%s」重复", name)
		}
		names[name] = true
		if len(input.Items) == 0 {
			return fmt.Errorf("包装方案「%s」至少需要一条包装材料", name)
		}
		seenMaterials := make(map[int]bool)
		for _, item := range input.Items {
			if item.RawMaterialID <= 0 || item.Quantity <= 0 {
				return fmt.Errorf("包装方案「%s」存在无效的原材料或用量", name)
			}
			if seenMaterials[item.RawMaterialID] {
				return fmt.Errorf("包装方案「%s」重复添加了同一原材料", name)
			}
			seenMaterials[item.RawMaterialID] = true
			var category string
			err := q.QueryRow(`SELECT COALESCE(material_category, '') FROM raw_materials WHERE id = ?`, item.RawMaterialID).Scan(&category)
			if err == sql.ErrNoRows {
				return fmt.Errorf("包装方案「%s」引用的原材料不存在", name)
			}
			if err != nil {
				return err
			}
			if category != MaterialCategoryPackaging {
				return fmt.Errorf("包装方案「%s」只能选择物料分类为“包装”的原材料", name)
			}
		}
	}
	return nil
}

// ValidateProductPackagingOptionsInput 在保存产品前校验包装方案。
func ValidateProductPackagingOptionsInput(inputs []PackagingOptionInput) error {
	return validatePackagingOptions(DB, inputs)
}

func validatePackagingMaterialsNotInBaseBOM(q queryer, productID int, inputs []PackagingOptionInput) error {
	rows, err := q.Query(`SELECT raw_material_id FROM product_bom WHERE product_id = ?
		UNION
		SELECT psbi.raw_material_id
		FROM product_series_bom_items psbi
		JOIN products p ON p.product_series_id = psbi.product_series_id
		WHERE p.id = ?`, productID, productID)
	if err != nil {
		return err
	}
	defer rows.Close()
	baseMaterials := make(map[int]bool)
	for rows.Next() {
		var rawMaterialID int
		if err := rows.Scan(&rawMaterialID); err != nil {
			return err
		}
		baseMaterials[rawMaterialID] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, input := range inputs {
		for _, item := range input.Items {
			if baseMaterials[item.RawMaterialID] {
				return fmt.Errorf("包装方案「%s」中的材料已在生产 BOM 中，请从生产 BOM 移除后再作为可选包装材料配置，避免重复扣料", strings.TrimSpace(input.Name))
			}
		}
	}
	return nil
}

// SaveProductPackagingOptions 保存产品的非裸包方案；从界面移除的旧方案只停用，不删除历史数据。
func SaveProductPackagingOptions(productID int, inputs []PackagingOptionInput) error {
	if productID <= 0 {
		return fmt.Errorf("产品ID无效")
	}
	if err := ValidateProductPackagingOptionsInput(inputs); err != nil {
		return err
	}
	if err := validatePackagingMaterialsNotInBaseBOM(DB, productID, inputs); err != nil {
		return err
	}
	tx, err := DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := ensureBarePackagingOptionForProduct(tx, productID); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE product_packaging_options SET status = 0
		WHERE product_id = ? AND is_bare = 0`, productID); err != nil {
		return err
	}
	for index, input := range inputs {
		name := strings.TrimSpace(input.Name)
		optionID := input.ID
		if optionID > 0 {
			var count int
			if err := tx.QueryRow(`SELECT COUNT(*) FROM product_packaging_options
				WHERE id = ? AND product_id = ? AND is_bare = 0`, optionID, productID).Scan(&count); err != nil {
				return err
			}
			if count == 0 {
				return fmt.Errorf("包装方案「%s」不存在或不属于当前产品", name)
			}
			if _, err := tx.Exec(`UPDATE product_packaging_options
				SET name = ?, status = 1, sort_order = ? WHERE id = ? AND product_id = ?`,
				name, index+1, optionID, productID); err != nil {
				return err
			}
		} else {
			result, err := tx.Exec(`INSERT INTO product_packaging_options
				(product_id, name, is_bare, is_default, status, sort_order)
				VALUES (?, ?, 0, 0, 1, ?)`, productID, name, index+1)
			if err != nil {
				return err
			}
			inserted, err := result.LastInsertId()
			if err != nil {
				return err
			}
			optionID = int(inserted)
		}
		if _, err := tx.Exec(`DELETE FROM product_packaging_bom_items WHERE packaging_option_id = ?`, optionID); err != nil {
			return err
		}
		for _, item := range input.Items {
			if _, err := tx.Exec(`INSERT INTO product_packaging_bom_items
				(packaging_option_id, raw_material_id, quantity) VALUES (?, ?, ?)`,
				optionID, item.RawMaterialID, canonicalQty(item.Quantity)); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// ResolveOrderItemPackagingTx 解析订单明细选用的包装方案。未传方案时默认裸包。
func ResolveOrderItemPackagingTx(q queryer, productID, optionID int) (*PackagingOption, []PackagingBOMItem, error) {
	if productID <= 0 {
		return nil, nil, fmt.Errorf("产品ID无效")
	}
	var option PackagingOption
	var bare, def int
	var err error
	if optionID <= 0 {
		err = q.QueryRow(`SELECT id, product_id, name, is_bare, is_default, status, sort_order
			FROM product_packaging_options
			WHERE product_id = ? AND is_bare = 1 AND status = 1
			ORDER BY id ASC LIMIT 1`, productID).
			Scan(&option.ID, &option.ProductID, &option.Name, &bare, &def, &option.Status, &option.SortOrder)
	} else {
		err = q.QueryRow(`SELECT id, product_id, name, is_bare, is_default, status, sort_order
			FROM product_packaging_options
			WHERE id = ? AND product_id = ? AND status = 1`, optionID, productID).
			Scan(&option.ID, &option.ProductID, &option.Name, &bare, &def, &option.Status, &option.SortOrder)
	}
	if err == sql.ErrNoRows {
		if optionID <= 0 {
			return nil, nil, nil
		}
		return nil, nil, fmt.Errorf("所选包装方案不存在、已停用或不属于当前产品")
	}
	if err != nil {
		return nil, nil, err
	}
	option.IsBare = bare == 1
	option.IsDefault = def == 1
	option.Items = []PackagingBOMItem{}
	if option.IsBare {
		return &option, option.Items, nil
	}
	rows, err := q.Query(`SELECT pbi.id, pbi.raw_material_id, rm.name, COALESCE(rm.spec, ''), COALESCE(rm.unit, ''), pbi.quantity
		FROM product_packaging_bom_items pbi
		JOIN raw_materials rm ON rm.id = pbi.raw_material_id
		WHERE pbi.packaging_option_id = ?
		ORDER BY pbi.id ASC`, option.ID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var item PackagingBOMItem
		if err := rows.Scan(&item.ID, &item.RawMaterialID, &item.RawMaterialName, &item.Spec, &item.Unit, &item.Quantity); err != nil {
			return nil, nil, err
		}
		option.Items = append(option.Items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	if len(option.Items) == 0 {
		return nil, nil, fmt.Errorf("包装方案「%s」尚未配置包装材料", option.Name)
	}
	return &option, option.Items, nil
}

// InsertOrderItemPackagingSnapshotTx 保存订单明细包装 BOM 快照；裸包不写明细行。
func InsertOrderItemPackagingSnapshotTx(tx *sql.Tx, orderID, orderItemID, productID, optionID int, optionName string, orderQuantity float64, items []PackagingBOMItem) error {
	if _, err := tx.Exec(`DELETE FROM order_item_packaging_snapshot WHERE order_item_id = ?`, orderItemID); err != nil {
		return err
	}
	for _, item := range items {
		planned := canonicalQty(item.Quantity * orderQuantity)
		if _, err := tx.Exec(`INSERT INTO order_item_packaging_snapshot
			(order_id, order_item_id, product_id, packaging_option_id, packaging_option_name,
			 raw_material_id, quantity_per_unit, planned_quantity)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			orderID, orderItemID, productID, optionID, optionName, item.RawMaterialID,
			canonicalQty(item.Quantity), planned); err != nil {
			return err
		}
	}
	return nil
}

func getOrderItemPackagingSnapshot(q queryer, orderItemID int) ([]OrderItemPackagingLine, error) {
	rows, err := q.Query(`SELECT s.id, s.order_id, s.order_item_id, s.product_id,
		s.packaging_option_id, s.packaging_option_name, s.raw_material_id, rm.name,
		COALESCE(rm.spec, ''), COALESCE(rm.unit, ''), s.quantity_per_unit, s.planned_quantity
		FROM order_item_packaging_snapshot s
		JOIN raw_materials rm ON rm.id = s.raw_material_id
		WHERE s.order_item_id = ?
		ORDER BY s.id ASC`, orderItemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var lines []OrderItemPackagingLine
	for rows.Next() {
		var line OrderItemPackagingLine
		if err := rows.Scan(&line.ID, &line.OrderID, &line.OrderItemID, &line.ProductID,
			&line.PackagingOptionID, &line.PackagingName, &line.RawMaterialID, &line.RawMaterialName,
			&line.Spec, &line.Unit, &line.QuantityPerUnit, &line.PlannedQuantity); err != nil {
			return nil, err
		}
		lines = append(lines, line)
	}
	return lines, rows.Err()
}

func GetOrderItemPackagingSnapshot(orderItemID int) ([]OrderItemPackagingLine, error) {
	return getOrderItemPackagingSnapshot(DB, orderItemID)
}

func GetOrderItemPackagingSnapshotTx(tx *sql.Tx, orderItemID int) ([]OrderItemPackagingLine, error) {
	return getOrderItemPackagingSnapshot(tx, orderItemID)
}

func packagingQuantityForShipment(quantityPerUnit, fulfilledQuantity float64) float64 {
	return canonicalQty(quantityPerUnit * fulfilledQuantity)
}

// ConsumeOrderItemPackagingTx 按本次实际发货数量扣减订单包装材料。
// 该动作与成品出库处于同一事务，任一包材不足时整张送货单回滚。
func ConsumeOrderItemPackagingTx(tx *sql.Tx, outboundID int64, outboundNo string, orderItemID int, fulfilledQuantity float64, occurredAt time.Time, userID int) ([]OrderItemPackagingLine, error) {
	if orderItemID <= 0 || fulfilledQuantity <= 0 {
		return nil, nil
	}
	lines, err := GetOrderItemPackagingSnapshotTx(tx, orderItemID)
	if err != nil {
		return nil, err
	}
	for _, line := range lines {
		consume := packagingQuantityForShipment(line.QuantityPerUnit, fulfilledQuantity)
		if consume <= 0 {
			continue
		}
		if _, err := ApplyStockDeltaTx(tx, StockMovementInput{
			ItemType:        InventoryItemRawMaterial,
			ItemID:          line.RawMaterialID,
			Quantity:        -consume,
			MovementType:    MovementPackagingConsume,
			ReferenceType:   "product_outbound",
			ReferenceID:     outboundID,
			ReferenceNo:     outboundNo,
			OrderItemID:     orderItemID,
			CreatedByUserID: userID,
			OccurredAt:      occurredAt,
			Remark:          "订单包装消耗：" + line.PackagingName,
		}); err != nil {
			return nil, fmt.Errorf("包装材料「%s」扣减失败：%w", line.RawMaterialName, err)
		}
	}
	return lines, nil
}

// PackagingDemandFromOpenOrders 按未发货数量汇总彩盒等订单包装材料需求。
// 与生产需求不同，包装需求不按裸品库存抵扣：客户选择彩盒后，即使裸品库存充足仍需备彩盒。
func PackagingDemandFromOpenOrders() (map[int]float64, error) {
	result := make(map[int]float64)
	rows, err := DB.Query(`SELECT s.raw_material_id,
		SUM(s.quantity_per_unit * GREATEST(oi.quantity - COALESCE(shipped.qty, 0), 0)) AS demand
		FROM order_item_packaging_snapshot s
		JOIN order_items oi ON oi.id = s.order_item_id
		JOIN orders o ON o.id = oi.order_id
		LEFT JOIN (
			SELECT order_item_id, SUM(quantity) AS qty
			FROM product_outbound_items
			WHERE order_item_id > 0
			GROUP BY order_item_id
		) shipped ON shipped.order_item_id = oi.id
		WHERE o.status IN (0, 1, 2)
		GROUP BY s.raw_material_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var rawMaterialID int
		var demand float64
		if err := rows.Scan(&rawMaterialID, &demand); err != nil {
			return nil, err
		}
		result[rawMaterialID] = canonicalQty(demand)
	}
	return result, rows.Err()
}
