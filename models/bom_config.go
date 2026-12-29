package models

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"
)

const (
	MaterialCategoryInk       = "ink"
	MaterialCategoryPackaging = "packaging"
	MaterialCategoryAuxiliary = "auxiliary"
	MaterialCategoryOther     = "other"

	BOMSourceResolved = "resolved"
	BOMSourceCustom   = "custom"
)

type ProductSeries struct {
	ID                 int                  `json:"id"`
	Code               string               `json:"code"`
	Name               string               `json:"name"`
	ColorCount         int                  `json:"color_count"`
	DefaultInkSeriesID int                  `json:"default_ink_series_id"`
	DefaultInkSeries   string               `json:"default_ink_series"`
	Status             int                  `json:"status"`
	CreatedAt          time.Time            `json:"created_at"`
	Colors             []ProductSeriesColor `json:"colors,omitempty"`
	AllowedInkSeries   []InkSeries          `json:"allowed_ink_series,omitempty"`
}

type ProductSeriesColor struct {
	ID              int     `json:"id"`
	ProductSeriesID int     `json:"product_series_id"`
	ColorCode       string  `json:"color_code"`
	ColorName       string  `json:"color_name"`
	SlotNo          int     `json:"slot_no"`
	DefaultQuantity float64 `json:"default_quantity"`
}

type InkSeries struct {
	ID        int              `json:"id"`
	Code      string           `json:"code"`
	Name      string           `json:"name"`
	Supplier  string           `json:"supplier"`
	Status    int              `json:"status"`
	CreatedAt time.Time        `json:"created_at"`
	Colors    []InkSeriesColor `json:"colors,omitempty"`
}

type InkSeriesColor struct {
	ID            int    `json:"id"`
	InkSeriesID   int    `json:"ink_series_id"`
	ColorCode     string `json:"color_code"`
	ColorName     string `json:"color_name"`
	SlotNo        int    `json:"slot_no"`
	RawMaterialID int    `json:"raw_material_id"`
	MaterialName  string `json:"material_name"`
	Spec          string `json:"spec"`
	Unit          string `json:"unit"`
}

type BOMInputItem struct {
	RawMaterialID int     `json:"raw_material_id"`
	Quantity      float64 `json:"quantity"`
	ComponentRole string  `json:"component_role"`
	ColorCode     string  `json:"color_code"`
	ColorSlot     int     `json:"color_slot"`
}

type BOMLine struct {
	RawMaterialID   int     `json:"raw_material_id"`
	RawMaterialName string  `json:"raw_material_name"`
	Spec            string  `json:"spec"`
	Unit            string  `json:"unit"`
	Quantity        float64 `json:"quantity"`
	ComponentRole   string  `json:"component_role"`
	ColorCode       string  `json:"color_code"`
	ColorName       string  `json:"color_name"`
	ColorSlot       int     `json:"color_slot"`
	SourceType      string  `json:"source_type"`
}

type ProductInkBOM struct {
	ProductID       int       `json:"product_id"`
	ProductSeriesID int       `json:"product_series_id"`
	ColorCode       string    `json:"color_code"`
	ColorName       string    `json:"color_name"`
	InkSeriesID     int       `json:"ink_series_id"`
	InkSeriesCode   string    `json:"ink_series_code"`
	InkSeriesName   string    `json:"ink_series_name"`
	Items           []BOMLine `json:"items"`
}

type OrderItemBOMLine struct {
	ID              int     `json:"id"`
	OrderID         int     `json:"order_id"`
	OrderItemID     int     `json:"order_item_id"`
	ProductID       int     `json:"product_id"`
	InkSeriesID     int     `json:"ink_series_id"`
	RawMaterialID   int     `json:"raw_material_id"`
	RawMaterialName string  `json:"raw_material_name"`
	Spec            string  `json:"spec"`
	Unit            string  `json:"unit"`
	QuantityPerUnit float64 `json:"quantity_per_unit"`
	PlannedQuantity float64 `json:"planned_quantity"`
	ComponentRole   string  `json:"component_role"`
	ColorCode       string  `json:"color_code"`
	ColorName       string  `json:"color_name"`
	SourceType      string  `json:"source_type"`
}

type ProductionBOMUsage struct {
	ID              int       `json:"id"`
	ProductionNo    string    `json:"production_no"`
	OrderID         int       `json:"order_id"`
	OrderItemID     int       `json:"order_item_id"`
	ProductID       int       `json:"product_id"`
	RawMaterialID   int       `json:"raw_material_id"`
	RawMaterialName string    `json:"raw_material_name"`
	PlannedQuantity float64   `json:"planned_quantity"`
	ActualQuantity  float64   `json:"actual_quantity"`
	UnitCost        float64   `json:"unit_cost"`
	TotalCost       float64   `json:"total_cost"`
	CreatedAt       time.Time `json:"created_at"`
}

type queryer interface {
	Query(string, ...interface{}) (*sql.Rows, error)
	QueryRow(string, ...interface{}) *sql.Row
}

// EnsureBOMConfiguration 创建产品系列、墨水系列、BOM 快照和生产领料表。
// 该迁移只新增和回填，不删除旧 BOM 数据。
func EnsureBOMConfiguration() error {
	columns := []struct {
		table      string
		column     string
		definition string
	}{
		{"products", "product_series_id", "INT NOT NULL DEFAULT 0 COMMENT '产品系列ID'"},
		{"products", "color_code", "VARCHAR(30) NOT NULL DEFAULT '' COMMENT '颜色代码'"},
		{"products", "color_name", "VARCHAR(50) NOT NULL DEFAULT '' COMMENT '颜色名称'"},
		{"raw_materials", "material_category", "VARCHAR(30) NOT NULL DEFAULT 'other' COMMENT '物料分类：ink/packaging/auxiliary/other'"},
		{"raw_materials", "color_code", "VARCHAR(30) NOT NULL DEFAULT '' COMMENT '颜色代码'"},
		{"raw_materials", "color_name", "VARCHAR(50) NOT NULL DEFAULT '' COMMENT '颜色名称'"},
		{"raw_materials", "color_slot", "INT NOT NULL DEFAULT 0 COMMENT '颜色槽位'"},
		{"order_items", "ink_series_id", "INT NOT NULL DEFAULT 0 COMMENT '订单实际选用的墨水系列ID'"},
		{"order_items", "bom_customized", "TINYINT NOT NULL DEFAULT 0 COMMENT '是否客户定制BOM'"},
		{"order_items", "bom_note", "VARCHAR(255) NOT NULL DEFAULT '' COMMENT '订单BOM备注'"},
	}
	for _, col := range columns {
		if err := ensureColumn(col.table, col.column, col.definition); err != nil {
			return err
		}
	}

	statements := []string{
		`CREATE TABLE IF NOT EXISTS product_series (
			id INT AUTO_INCREMENT PRIMARY KEY,
			code VARCHAR(50) NOT NULL,
			name VARCHAR(100) NOT NULL DEFAULT '',
			color_count TINYINT NOT NULL DEFAULT 4,
			default_ink_series_id INT NOT NULL DEFAULT 0,
			status TINYINT NOT NULL DEFAULT 1,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE KEY uniq_product_series_code (code)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='产品系列'`,
		`CREATE TABLE IF NOT EXISTS product_series_colors (
			id INT AUTO_INCREMENT PRIMARY KEY,
			product_series_id INT NOT NULL,
			color_code VARCHAR(30) NOT NULL,
			color_name VARCHAR(50) NOT NULL DEFAULT '',
			slot_no INT NOT NULL DEFAULT 0,
			default_quantity DECIMAL(14,6) NOT NULL DEFAULT 1,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE KEY uniq_product_series_color (product_series_id, color_code),
			UNIQUE KEY uniq_product_series_slot (product_series_id, slot_no),
			KEY idx_product_series_color_series (product_series_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='产品系列颜色槽位'`,
		`CREATE TABLE IF NOT EXISTS ink_series (
			id INT AUTO_INCREMENT PRIMARY KEY,
			code VARCHAR(50) NOT NULL,
			name VARCHAR(100) NOT NULL DEFAULT '',
			supplier VARCHAR(100) NOT NULL DEFAULT '',
			status TINYINT NOT NULL DEFAULT 1,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE KEY uniq_ink_series_code (code)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='供应商墨水系列'`,
		`CREATE TABLE IF NOT EXISTS ink_series_colors (
			id INT AUTO_INCREMENT PRIMARY KEY,
			ink_series_id INT NOT NULL,
			color_code VARCHAR(30) NOT NULL,
			color_name VARCHAR(50) NOT NULL DEFAULT '',
			slot_no INT NOT NULL DEFAULT 0,
			raw_material_id INT NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE KEY uniq_ink_series_color (ink_series_id, color_code),
			UNIQUE KEY uniq_ink_series_slot (ink_series_id, slot_no),
			KEY idx_ink_series_color_raw (raw_material_id),
			KEY idx_ink_series_color_series (ink_series_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='墨水系列颜色与原材料映射'`,
		`CREATE TABLE IF NOT EXISTS product_series_ink_series (
			id INT AUTO_INCREMENT PRIMARY KEY,
			product_series_id INT NOT NULL,
			ink_series_id INT NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE KEY uniq_product_series_ink (product_series_id, ink_series_id),
			KEY idx_product_series_ink_series (ink_series_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='产品系列允许使用的墨水系列'`,
		`CREATE TABLE IF NOT EXISTS product_series_bom_items (
			id INT AUTO_INCREMENT PRIMARY KEY,
			product_series_id INT NOT NULL,
			raw_material_id INT NOT NULL,
			quantity DECIMAL(14,6) NOT NULL DEFAULT 0,
			component_role VARCHAR(30) NOT NULL DEFAULT 'common',
			color_code VARCHAR(30) NOT NULL DEFAULT '',
			color_slot INT NOT NULL DEFAULT 0,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE KEY uniq_product_series_bom_item (product_series_id, raw_material_id),
			KEY idx_product_series_bom_series (product_series_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='产品系列公共BOM'`,
		`CREATE TABLE IF NOT EXISTS product_series_versions (
			id BIGINT AUTO_INCREMENT PRIMARY KEY,
			product_series_id INT NOT NULL,
			version_no INT NOT NULL,
			change_type VARCHAR(40) NOT NULL DEFAULT '',
			reason VARCHAR(500) NOT NULL DEFAULT '',
			snapshot_json LONGTEXT NOT NULL,
			created_by_user_id INT NOT NULL DEFAULT 0,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE KEY uniq_product_series_version (product_series_id, version_no),
			KEY idx_product_series_version_series (product_series_id),
			CONSTRAINT fk_product_series_version_series FOREIGN KEY (product_series_id) REFERENCES product_series(id) ON DELETE CASCADE
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='产品系列BOM配置版本'`,
		`CREATE TABLE IF NOT EXISTS order_item_bom_versions (
			id BIGINT AUTO_INCREMENT PRIMARY KEY,
			order_id INT NOT NULL,
			order_item_id INT NOT NULL,
			version_no INT NOT NULL,
			reason VARCHAR(500) NOT NULL DEFAULT '',
			snapshot_json LONGTEXT NOT NULL,
			created_by_user_id INT NOT NULL DEFAULT 0,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE KEY uniq_order_item_bom_version (order_item_id, version_no),
			KEY idx_order_item_bom_version_order (order_id),
			CONSTRAINT fk_order_item_bom_version_order FOREIGN KEY (order_id) REFERENCES orders(id) ON DELETE CASCADE,
			CONSTRAINT fk_order_item_bom_version_item FOREIGN KEY (order_item_id) REFERENCES order_items(id) ON DELETE CASCADE
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='订单明细BOM变更版本'`,
		`CREATE TABLE IF NOT EXISTS order_item_bom_snapshot (
			id BIGINT AUTO_INCREMENT PRIMARY KEY,
			order_id INT NOT NULL,
			order_item_id INT NOT NULL,
			product_id INT NOT NULL,
			ink_series_id INT NOT NULL DEFAULT 0,
			raw_material_id INT NOT NULL,
			quantity_per_unit DECIMAL(14,6) NOT NULL DEFAULT 0,
			planned_quantity DECIMAL(14,3) NOT NULL DEFAULT 0,
			component_role VARCHAR(30) NOT NULL DEFAULT '',
			color_code VARCHAR(30) NOT NULL DEFAULT '',
			color_name VARCHAR(50) NOT NULL DEFAULT '',
			source_type VARCHAR(20) NOT NULL DEFAULT 'resolved',
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE KEY uniq_order_item_bom_material (order_item_id, raw_material_id),
			KEY idx_order_item_bom_order (order_id),
			KEY idx_order_item_bom_item (order_item_id),
			KEY idx_order_item_bom_series (ink_series_id),
			CONSTRAINT fk_order_item_bom_order FOREIGN KEY (order_id) REFERENCES orders(id) ON DELETE CASCADE,
			CONSTRAINT fk_order_item_bom_item FOREIGN KEY (order_item_id) REFERENCES order_items(id) ON DELETE CASCADE,
			CONSTRAINT fk_order_item_bom_product FOREIGN KEY (product_id) REFERENCES products(id) ON DELETE CASCADE,
			CONSTRAINT fk_order_item_bom_raw FOREIGN KEY (raw_material_id) REFERENCES raw_materials(id) ON DELETE CASCADE
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='订单明细BOM快照'`,
		`CREATE TABLE IF NOT EXISTS production_bom_usage (
			id BIGINT AUTO_INCREMENT PRIMARY KEY,
			production_no VARCHAR(64) NOT NULL,
			order_id INT NOT NULL DEFAULT 0,
			order_item_id INT NOT NULL DEFAULT 0,
			product_id INT NOT NULL,
			raw_material_id INT NOT NULL,
			planned_quantity DECIMAL(14,3) NOT NULL DEFAULT 0,
			actual_quantity DECIMAL(14,3) NOT NULL DEFAULT 0,
			unit_cost DECIMAL(14,4) NOT NULL DEFAULT 0,
			total_cost DECIMAL(14,2) NOT NULL DEFAULT 0,
			created_by_user_id INT NOT NULL DEFAULT 0,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			KEY idx_production_bom_no (production_no),
			KEY idx_production_bom_order_item (order_item_id),
			KEY idx_production_bom_product (product_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='生产实际BOM领料记录'`,
		`CREATE TABLE IF NOT EXISTS bom_change_logs (
			id BIGINT AUTO_INCREMENT PRIMARY KEY,
			action_type VARCHAR(40) NOT NULL,
			scope_type VARCHAR(40) NOT NULL,
			scope_id INT NOT NULL DEFAULT 0,
			source_value TEXT,
			target_value TEXT,
			details TEXT,
			created_by_user_id INT NOT NULL DEFAULT 0,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			KEY idx_bom_change_action (action_type),
			KEY idx_bom_change_scope (scope_type, scope_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='BOM变更审计日志'`,
	}
	for _, statement := range statements {
		if _, err := DB.Exec(statement); err != nil {
			return err
		}
	}
	if err := ensureColumn("product_series_colors", "default_quantity", "DECIMAL(14,6) NOT NULL DEFAULT 1 COMMENT '该颜色默认单件墨水用量'"); err != nil {
		return err
	}
	if err := ensureIndex("products", "idx_products_series_color", "`product_series_id`, `color_code`"); err != nil {
		return err
	}
	if err := migrateBlackColorCodeAndSlot(); err != nil {
		return err
	}
	if err := migrateIndependentInkFromProductBOM(); err != nil {
		return err
	}
	return backfillBOMVersions()
}

const blackColorSlotMigration = "black_color_bk_slot_one_v1"

type colorSlotMigrationRow struct {
	ID        int
	ColorCode string
	ColorName string
	SlotNo    int
}

func normalizeBlackColorCode(code, name string) string {
	code = strings.TrimSpace(code)
	name = strings.TrimSpace(name)
	if strings.EqualFold(code, "K") || name == "黑色" {
		return "BK"
	}
	return code
}

func isBlackColor(code, name string) bool {
	code = strings.TrimSpace(code)
	name = strings.TrimSpace(name)
	return strings.EqualFold(code, "K") || strings.EqualFold(code, "BK") || name == "黑色"
}

// migrateBlackColorCodeAndSlot 将存量配置中的黑色统一为 BK，并调整为第 1 槽位。
// 只迁移当前主数据；历史订单 BOM 快照和版本快照保持原样。
func migrateBlackColorCodeAndSlot() error {
	if _, err := DB.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		migration_name VARCHAR(100) PRIMARY KEY,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`); err != nil {
		return err
	}
	var count int
	if err := DB.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE migration_name = ?`, blackColorSlotMigration).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	tx, err := DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := reorderBlackColorFirstTx(tx, "product_series_colors", "product_series_id"); err != nil {
		return err
	}
	if err := reorderBlackColorFirstTx(tx, "ink_series_colors", "ink_series_id"); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE products SET color_code = 'BK' WHERE UPPER(color_code) = 'K'`); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE raw_materials
		SET color_code = 'BK', color_slot = 1
		WHERE UPPER(color_code) IN ('K', 'BK') OR color_name = '黑色'`); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE product_series_bom_items
		SET color_code = 'BK', color_slot = 1
		WHERE UPPER(color_code) IN ('K', 'BK')`); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO schema_migrations (migration_name) VALUES (?)`, blackColorSlotMigration); err != nil {
		return err
	}
	return tx.Commit()
}

func reorderBlackColorFirstTx(tx *sql.Tx, table, groupColumn string) error {
	query := fmt.Sprintf(`SELECT %s, id, color_code, color_name, slot_no
		FROM %s ORDER BY %s, slot_no, id`, groupColumn, table, groupColumn)
	rows, err := tx.Query(query)
	if err != nil {
		return err
	}

	var groupIDs []int
	groups := make(map[int][]colorSlotMigrationRow)
	for rows.Next() {
		var groupID int
		var color colorSlotMigrationRow
		if err := rows.Scan(&groupID, &color.ID, &color.ColorCode, &color.ColorName, &color.SlotNo); err != nil {
			rows.Close()
			return err
		}
		if _, exists := groups[groupID]; !exists {
			groupIDs = append(groupIDs, groupID)
		}
		groups[groupID] = append(groups[groupID], color)
	}
	if err := rows.Close(); err != nil {
		return err
	}

	for _, groupID := range groupIDs {
		colors := groups[groupID]
		blackIndex := -1
		for i, color := range colors {
			if isBlackColor(color.ColorCode, color.ColorName) {
				if blackIndex >= 0 {
					return fmt.Errorf("%s 中分组 %d 存在多个黑色颜色", table, groupID)
				}
				blackIndex = i
			}
		}
		if blackIndex < 0 {
			continue
		}

		ordered := make([]colorSlotMigrationRow, 0, len(colors))
		ordered = append(ordered, colors[blackIndex])
		ordered = append(ordered, colors[:blackIndex]...)
		ordered = append(ordered, colors[blackIndex+1:]...)

		unchanged := ordered[0].SlotNo == 1 && ordered[0].ColorCode == "BK"
		for i, color := range ordered {
			if color.SlotNo != i+1 || color.ColorCode != normalizeBlackColorCode(color.ColorCode, color.ColorName) {
				unchanged = false
				break
			}
		}
		if unchanged {
			continue
		}

		// 先写入互不冲突的临时槽位，避免移动槽位时触发唯一索引冲突。
		if _, err := tx.Exec(fmt.Sprintf(`UPDATE %s SET slot_no = -id WHERE %s = ?`, table, groupColumn), groupID); err != nil {
			return err
		}
		for i, color := range ordered {
			code := normalizeBlackColorCode(color.ColorCode, color.ColorName)
			name := color.ColorName
			if isBlackColor(code, name) && name == "" {
				name = "黑色"
			}
			if _, err := tx.Exec(fmt.Sprintf(`UPDATE %s SET color_code = ?, color_name = ?, slot_no = ? WHERE id = ? AND %s = ?`, table, groupColumn),
				code, name, i+1, color.ID, groupID); err != nil {
				return err
			}
		}
	}
	return nil
}

const productBOMInkSeparationMigration = "product_bom_ink_separation_v1"

// migrateIndependentInkFromProductBOM 清理历史专属 BOM 和公共 BOM 中
// 与系列自动墨水重复的墨水行。历史订单快照不修改。
func migrateIndependentInkFromProductBOM() error {
	var count int
	if err := DB.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE migration_name = ?`, productBOMInkSeparationMigration).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	tx, err := DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE psbi FROM product_series_bom_items psbi
		JOIN product_series ps ON ps.id = psbi.product_series_id
		JOIN raw_materials rm ON rm.id = psbi.raw_material_id
		WHERE ps.default_ink_series_id > 0
		  AND (rm.material_category = 'ink' OR EXISTS (
			SELECT 1 FROM ink_series_colors isc WHERE isc.raw_material_id = psbi.raw_material_id
		  ))`); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE pb FROM product_bom pb
		JOIN products p ON p.id = pb.product_id
		JOIN product_series ps ON ps.id = p.product_series_id
		JOIN raw_materials rm ON rm.id = pb.raw_material_id
		WHERE ps.default_ink_series_id > 0
		  AND p.color_code <> ''
		  AND (rm.material_category = 'ink' OR EXISTS (
			SELECT 1 FROM ink_series_colors isc WHERE isc.raw_material_id = pb.raw_material_id
		  ))`); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO schema_migrations (migration_name) VALUES (?)`, productBOMInkSeparationMigration); err != nil {
		return err
	}
	return tx.Commit()
}

func defaultSeriesColors(count int) []ProductSeriesColor {
	base := []ProductSeriesColor{
		{ColorCode: "BK", ColorName: "黑色", SlotNo: 1, DefaultQuantity: 1},
		{ColorCode: "C", ColorName: "青色", SlotNo: 2, DefaultQuantity: 1},
		{ColorCode: "M", ColorName: "品红", SlotNo: 3, DefaultQuantity: 1},
		{ColorCode: "Y", ColorName: "黄色", SlotNo: 4, DefaultQuantity: 1},
		{ColorCode: "LC", ColorName: "浅青", SlotNo: 5, DefaultQuantity: 1},
		{ColorCode: "LM", ColorName: "浅品红", SlotNo: 6, DefaultQuantity: 1},
	}
	if count <= 0 || count > len(base) {
		count = 4
	}
	return append([]ProductSeriesColor(nil), base[:count]...)
}

// CreateProductSeriesWithProducts 创建产品系列、颜色槽位，并自动生成颜色产品。
func CreateProductSeriesWithProducts(code, name string, colorCount, defaultInkSeriesID int, colors []ProductSeriesColor, allowedInkSeriesIDs []int, unit, packaging string, price float64, createdByUserID int) (int, []int, error) {
	return CreateProductSeries(code, name, colorCount, defaultInkSeriesID, colors, allowedInkSeriesIDs, unit, packaging, price, true, createdByUserID)
}

// CreateProductSeries 创建产品系列配置。createProducts=false 时仅创建系列和颜色槽位，
// 用于已有产品场景，后续通过“绑定已有产品”完成关联。
func CreateProductSeries(code, name string, colorCount, defaultInkSeriesID int, colors []ProductSeriesColor, allowedInkSeriesIDs []int, unit, packaging string, price float64, createProducts bool, createdByUserID int) (int, []int, error) {
	code = strings.TrimSpace(code)
	name = strings.TrimSpace(name)
	if code == "" {
		return 0, nil, fmt.Errorf("产品系列编码不能为空")
	}
	if colorCount <= 0 {
		colorCount = len(colors)
	}
	if colorCount <= 0 || colorCount > 12 {
		return 0, nil, fmt.Errorf("颜色数量必须在 1 到 12 之间")
	}
	if len(colors) == 0 {
		colors = defaultSeriesColors(colorCount)
	}
	if len(colors) != colorCount {
		return 0, nil, fmt.Errorf("颜色槽位数量必须等于颜色数量")
	}
	seenColor := make(map[string]bool)
	seenSlot := make(map[int]bool)
	for i := range colors {
		colors[i].ColorCode = normalizeBlackColorCode(colors[i].ColorCode, colors[i].ColorName)
		colors[i].ColorName = strings.TrimSpace(colors[i].ColorName)
		if colors[i].ColorCode == "" {
			return 0, nil, fmt.Errorf("第 %d 个颜色代码不能为空", i+1)
		}
		if colors[i].SlotNo <= 0 {
			colors[i].SlotNo = i + 1
		}
		if colors[i].DefaultQuantity <= 0 {
			colors[i].DefaultQuantity = 1
		}
		if seenColor[colors[i].ColorCode] || seenSlot[colors[i].SlotNo] {
			return 0, nil, fmt.Errorf("颜色代码或槽位重复")
		}
		seenColor[colors[i].ColorCode] = true
		seenSlot[colors[i].SlotNo] = true
	}
	if strings.TrimSpace(unit) == "" {
		unit = "个"
	}

	tx, err := DB.Begin()
	if err != nil {
		return 0, nil, err
	}
	defer tx.Rollback()

	result, err := tx.Exec(`INSERT INTO product_series (code, name, color_count, default_ink_series_id) VALUES (?, ?, ?, ?)`,
		code, name, colorCount, defaultInkSeriesID)
	if err != nil {
		return 0, nil, fmt.Errorf("创建产品系列失败: %w", err)
	}
	seriesID64, err := result.LastInsertId()
	if err != nil {
		return 0, nil, err
	}
	seriesID := int(seriesID64)

	for _, color := range colors {
		if _, err := tx.Exec(`INSERT INTO product_series_colors (product_series_id, color_code, color_name, slot_no, default_quantity) VALUES (?, ?, ?, ?, ?)`,
			seriesID, color.ColorCode, color.ColorName, color.SlotNo, color.DefaultQuantity); err != nil {
			return 0, nil, fmt.Errorf("保存产品系列颜色失败: %w", err)
		}
	}
	allowed := make(map[int]bool)
	for _, inkID := range allowedInkSeriesIDs {
		if inkID > 0 {
			allowed[inkID] = true
		}
	}
	if defaultInkSeriesID > 0 {
		allowed[defaultInkSeriesID] = true
	}
	for inkID := range allowed {
		if _, err := tx.Exec(`INSERT INTO product_series_ink_series (product_series_id, ink_series_id) VALUES (?, ?)`, seriesID, inkID); err != nil {
			return 0, nil, fmt.Errorf("保存产品系列墨水系列关系失败: %w", err)
		}
	}

	productIDs := make([]int, 0, len(colors))
	if createProducts {
		for _, color := range colors {
			productName := code + " " + color.ColorName
			if color.ColorName == "" {
				productName = code + " " + color.ColorCode
			}
			res, err := tx.Exec(`INSERT INTO products (name, spec, unit, packaging, stock, avg_cost, price, product_series_id, color_code, color_name)
				VALUES (?, '', ?, ?, 0, 0, ?, ?, ?, ?)`, productName, unit, packaging, price, seriesID, color.ColorCode, color.ColorName)
			if err != nil {
				return 0, nil, fmt.Errorf("生成颜色产品「%s」失败: %w", productName, err)
			}
			productID, err := res.LastInsertId()
			if err != nil {
				return 0, nil, err
			}
			if err := ensureBarePackagingOptionForProduct(tx, int(productID)); err != nil {
				return 0, nil, fmt.Errorf("初始化产品裸包方案失败: %w", err)
			}
			productIDs = append(productIDs, int(productID))
		}
	}
	if err := CaptureProductSeriesVersionTx(tx, seriesID, "create", "创建产品系列", createdByUserID); err != nil {
		return 0, nil, err
	}
	if err := tx.Commit(); err != nil {
		return 0, nil, err
	}
	return seriesID, productIDs, nil
}

func ListProductSeries() ([]ProductSeries, error) {
	rows, err := DB.Query(`SELECT ps.id, ps.code, ps.name, ps.color_count,
		ps.default_ink_series_id, COALESCE(ins.name, ''), ps.status, ps.created_at
		FROM product_series ps
		LEFT JOIN ink_series ins ON ins.id = ps.default_ink_series_id
		ORDER BY ps.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []ProductSeries
	for rows.Next() {
		var s ProductSeries
		if err := rows.Scan(&s.ID, &s.Code, &s.Name, &s.ColorCount, &s.DefaultInkSeriesID, &s.DefaultInkSeries, &s.Status, &s.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}

func GetProductSeriesByID(id int) (*ProductSeries, error) {
	var s ProductSeries
	err := DB.QueryRow(`SELECT ps.id, ps.code, ps.name, ps.color_count,
		ps.default_ink_series_id, COALESCE(ins.name, ''), ps.status, ps.created_at
		FROM product_series ps LEFT JOIN ink_series ins ON ins.id = ps.default_ink_series_id
		WHERE ps.id = ?`, id).Scan(&s.ID, &s.Code, &s.Name, &s.ColorCount, &s.DefaultInkSeriesID, &s.DefaultInkSeries, &s.Status, &s.CreatedAt)
	if err != nil {
		return nil, err
	}
	s.Colors, err = listProductSeriesColors(id)
	if err != nil {
		return nil, err
	}
	s.AllowedInkSeries, err = GetProductSeriesAllowedInkSeries(id)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func listProductSeriesColors(seriesID int) ([]ProductSeriesColor, error) {
	rows, err := DB.Query(`SELECT id, product_series_id, color_code, color_name, slot_no, default_quantity
		FROM product_series_colors WHERE product_series_id = ? ORDER BY slot_no, id`, seriesID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []ProductSeriesColor
	for rows.Next() {
		var c ProductSeriesColor
		if err := rows.Scan(&c.ID, &c.ProductSeriesID, &c.ColorCode, &c.ColorName, &c.SlotNo, &c.DefaultQuantity); err != nil {
			return nil, err
		}
		result = append(result, c)
	}
	return result, rows.Err()
}

func ListInkSeries() ([]InkSeries, error) {
	rows, err := DB.Query(`SELECT id, code, name, supplier, status, created_at FROM ink_series ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []InkSeries
	for rows.Next() {
		var s InkSeries
		if err := rows.Scan(&s.ID, &s.Code, &s.Name, &s.Supplier, &s.Status, &s.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}

func GetInkSeriesByID(id int) (*InkSeries, error) {
	var s InkSeries
	err := DB.QueryRow(`SELECT id, code, name, supplier, status, created_at FROM ink_series WHERE id = ?`, id).
		Scan(&s.ID, &s.Code, &s.Name, &s.Supplier, &s.Status, &s.CreatedAt)
	if err != nil {
		return nil, err
	}
	rows, err := DB.Query(`SELECT isc.id, isc.ink_series_id, isc.color_code, isc.color_name, isc.slot_no,
		isc.raw_material_id, COALESCE(rm.name, ''), COALESCE(rm.spec, ''), COALESCE(rm.unit, '')
		FROM ink_series_colors isc LEFT JOIN raw_materials rm ON rm.id = isc.raw_material_id
		WHERE isc.ink_series_id = ? ORDER BY isc.slot_no, isc.id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var c InkSeriesColor
		if err := rows.Scan(&c.ID, &c.InkSeriesID, &c.ColorCode, &c.ColorName, &c.SlotNo, &c.RawMaterialID, &c.MaterialName, &c.Spec, &c.Unit); err != nil {
			return nil, err
		}
		s.Colors = append(s.Colors, c)
	}
	return &s, rows.Err()
}

func CreateInkSeries(code, name, supplier string, colors []InkSeriesColor) (int, error) {
	code = strings.TrimSpace(code)
	name = strings.TrimSpace(name)
	if code == "" {
		return 0, fmt.Errorf("墨水系列编码不能为空")
	}
	tx, err := DB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`INSERT INTO ink_series (code, name, supplier) VALUES (?, ?, ?)`, code, name, supplier)
	if err != nil {
		return 0, fmt.Errorf("创建墨水系列失败: %w", err)
	}
	id64, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	id := int(id64)
	if err := replaceInkSeriesColorsTx(tx, id, colors); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

func UpdateInkSeries(id int, code, name, supplier string, status int, colors []InkSeriesColor) error {
	if id <= 0 {
		return fmt.Errorf("墨水系列ID无效")
	}
	tx, err := DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE ink_series SET code = ?, name = ?, supplier = ?, status = ? WHERE id = ?`, strings.TrimSpace(code), strings.TrimSpace(name), strings.TrimSpace(supplier), status, id); err != nil {
		return err
	}
	if err := replaceInkSeriesColorsTx(tx, id, colors); err != nil {
		return err
	}
	return tx.Commit()
}

func replaceInkSeriesColorsTx(tx *sql.Tx, inkSeriesID int, colors []InkSeriesColor) error {
	if _, err := tx.Exec(`DELETE FROM ink_series_colors WHERE ink_series_id = ?`, inkSeriesID); err != nil {
		return err
	}
	seenCode := make(map[string]bool)
	seenSlot := make(map[int]bool)
	for i, c := range colors {
		c.ColorCode = normalizeBlackColorCode(c.ColorCode, c.ColorName)
		c.ColorName = strings.TrimSpace(c.ColorName)
		if c.ColorCode == "" {
			return fmt.Errorf("第 %d 个墨水颜色缺少颜色代码", i+1)
		}
		if c.SlotNo <= 0 {
			c.SlotNo = i + 1
		}
		if seenCode[c.ColorCode] || seenSlot[c.SlotNo] {
			return fmt.Errorf("墨水颜色代码或槽位重复")
		}
		seenCode[c.ColorCode] = true
		seenSlot[c.SlotNo] = true
		if c.RawMaterialID > 0 {
			var exists int
			if err := tx.QueryRow(`SELECT COUNT(*) FROM raw_materials WHERE id = ?`, c.RawMaterialID).Scan(&exists); err != nil {
				return err
			}
			if exists == 0 {
				return fmt.Errorf("原材料ID %d 不存在", c.RawMaterialID)
			}
		}
		if _, err := tx.Exec(`INSERT INTO ink_series_colors (ink_series_id, color_code, color_name, slot_no, raw_material_id) VALUES (?, ?, ?, ?, ?)`,
			inkSeriesID, c.ColorCode, c.ColorName, c.SlotNo, c.RawMaterialID); err != nil {
			return err
		}
	}
	return nil
}

func GetProductSeriesAllowedInkSeries(seriesID int) ([]InkSeries, error) {
	rows, err := DB.Query(`SELECT ins.id, ins.code, ins.name, ins.supplier, ins.status, ins.created_at
		FROM product_series_ink_series psi JOIN ink_series ins ON ins.id = psi.ink_series_id
		WHERE psi.product_series_id = ? AND ins.status = 1 ORDER BY ins.id`, seriesID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []InkSeries
	for rows.Next() {
		var s InkSeries
		if err := rows.Scan(&s.ID, &s.Code, &s.Name, &s.Supplier, &s.Status, &s.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}

func GetProductSeriesCommonBOM(seriesID int) ([]BOMLine, error) {
	return seriesCommonBOMTx(DB, seriesID)
}

func ReplaceProductSeriesCommonBOM(seriesID int, items []BOMInputItem, userID int, reason string) error {
	if seriesID <= 0 {
		return fmt.Errorf("产品系列ID无效")
	}
	if len(items) == 0 {
		return fmt.Errorf("公共 BOM 至少需要一行原材料")
	}
	seenRawMaterials := make(map[int]int)
	for i, item := range items {
		if item.RawMaterialID <= 0 || item.Quantity <= 0 {
			return fmt.Errorf("第 %d 行原材料或用量无效", i+1)
		}
		if firstRow, exists := seenRawMaterials[item.RawMaterialID]; exists {
			return fmt.Errorf("第 %d 行与第 %d 行选择了相同原材料，请合并后再保存", i+1, firstRow)
		}
		seenRawMaterials[item.RawMaterialID] = i + 1
	}

	tx, err := DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM product_series WHERE id = ?`, seriesID).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return fmt.Errorf("产品系列不存在")
	}
	if err := validateNoInkMaterials(tx, items); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM product_series_bom_items WHERE product_series_id = ?`, seriesID); err != nil {
		return err
	}
	for _, item := range items {
		role := strings.TrimSpace(item.ComponentRole)
		if role == "" {
			role = "common"
		}
		if _, err := tx.Exec(`INSERT INTO product_series_bom_items (product_series_id, raw_material_id, quantity, component_role, color_code, color_slot)
			VALUES (?, ?, ?, ?, ?, ?)`, seriesID, item.RawMaterialID, item.Quantity, role, item.ColorCode, item.ColorSlot); err != nil {
			return err
		}
	}
	if err := CaptureProductSeriesVersionTx(tx, seriesID, "common_bom", reason, userID); err != nil {
		return err
	}
	return tx.Commit()
}

func isInkMaterial(q queryer, rawMaterialID int) (bool, string, error) {
	var name string
	var count int
	if err := q.QueryRow(`SELECT rm.name,
		CASE WHEN rm.material_category = 'ink' OR EXISTS (
			SELECT 1 FROM ink_series_colors isc WHERE isc.raw_material_id = rm.id
		) THEN 1 ELSE 0 END
		FROM raw_materials rm WHERE rm.id = ?`, rawMaterialID).Scan(&name, &count); err != nil {
		if err == sql.ErrNoRows {
			return false, "", fmt.Errorf("原材料 ID %d 不存在", rawMaterialID)
		}
		return false, "", err
	}
	return count > 0, name, nil
}

func validateNoInkMaterials(q queryer, items []BOMInputItem) error {
	for _, item := range items {
		ink, name, err := isInkMaterial(q, item.RawMaterialID)
		if err != nil {
			return err
		}
		if strings.TrimSpace(item.ComponentRole) == "ink" || ink {
			return fmt.Errorf("墨水原材料「%s」不能加入产品系列公共 BOM，请在墨水系列中按颜色配置", name)
		}
	}
	return nil
}

// ValidateProductSpecificBOMInput 防止产品专属 BOM 重复添加系列自动墨水。
func ValidateProductSpecificBOMInput(productSeriesID int, colorCode string, rawMaterialIDs []int) error {
	if productSeriesID <= 0 || strings.TrimSpace(colorCode) == "" || len(rawMaterialIDs) == 0 {
		return nil
	}
	var defaultInkSeriesID int
	if err := DB.QueryRow(`SELECT COALESCE(default_ink_series_id, 0) FROM product_series WHERE id = ?`, productSeriesID).
		Scan(&defaultInkSeriesID); err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("产品系列不存在")
		}
		return err
	}
	if defaultInkSeriesID <= 0 {
		return nil
	}
	seen := make(map[int]bool)
	for _, rawMaterialID := range rawMaterialIDs {
		if rawMaterialID <= 0 {
			continue
		}
		if seen[rawMaterialID] {
			return fmt.Errorf("产品专属 BOM 中存在重复原材料")
		}
		seen[rawMaterialID] = true
		ink, name, err := isInkMaterial(DB, rawMaterialID)
		if err != nil {
			return err
		}
		if ink {
			return fmt.Errorf("产品已通过产品系列自动解析墨水，产品专属 BOM 不能重复添加「%s」；请在产品系列/墨水系列中维护墨水", name)
		}
	}
	return nil
}

func roleForCategory(category string) string {
	if category == MaterialCategoryInk {
		return "ink"
	}
	if category == MaterialCategoryPackaging {
		return "packaging"
	}
	if category == MaterialCategoryAuxiliary {
		return "auxiliary"
	}
	return "common"
}

func findInkSeriesColor(q queryer, inkSeriesID int, colorCode string, colorSlot int) (int, string, string, int, error) {
	query := `SELECT isc.raw_material_id, isc.color_code, isc.color_name, isc.slot_no
		FROM ink_series_colors isc WHERE isc.ink_series_id = ? AND isc.raw_material_id > 0`
	args := []interface{}{inkSeriesID}
	if colorCode != "" {
		query += ` AND isc.color_code = ?`
		args = append(args, colorCode)
	} else if colorSlot > 0 {
		query += ` AND isc.slot_no = ?`
		args = append(args, colorSlot)
	} else {
		return 0, "", "", 0, fmt.Errorf("墨水物料缺少颜色代码或颜色槽位")
	}
	query += ` ORDER BY isc.slot_no, isc.id LIMIT 1`
	var rawID, slot int
	var code, name string
	if err := q.QueryRow(query, args...).Scan(&rawID, &code, &name, &slot); err != nil {
		if err == sql.ErrNoRows {
			return 0, "", "", 0, fmt.Errorf("墨水系列 ID %d 未配置颜色 %s", inkSeriesID, colorCode)
		}
		return 0, "", "", 0, err
	}
	return rawID, code, name, slot, nil
}

// applyInkMaterialLine 根据原材料分类和墨水系列映射识别墨水行。
// 存量原材料的 material_category 可能仍是 other，因此不能只依赖分类字段。
func applyInkMaterialLine(q queryer, line *BOMLine, category string) error {
	if line.ComponentRole == "" {
		line.ComponentRole = roleForCategory(category)
	}
	var colorCode, colorName string
	var colorSlot int
	err := q.QueryRow(`SELECT color_code, color_name, slot_no
		FROM ink_series_colors WHERE raw_material_id = ? ORDER BY id LIMIT 1`, line.RawMaterialID).
		Scan(&colorCode, &colorName, &colorSlot)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	line.ComponentRole = "ink"
	if line.ColorCode == "" {
		line.ColorCode = colorCode
	}
	if line.ColorName == "" {
		line.ColorName = colorName
	}
	if line.ColorSlot <= 0 {
		line.ColorSlot = colorSlot
	}
	return nil
}

// GetProductInkBOM 返回产品当前墨水系列和颜色自动解析出的墨水 BOM。
func GetProductInkBOM(productID, inkSeriesID int) (*ProductInkBOM, error) {
	return getProductInkBOM(DB, productID, inkSeriesID)
}

func getProductInkBOM(q queryer, productID, inkSeriesID int) (*ProductInkBOM, error) {
	result := &ProductInkBOM{ProductID: productID}
	var defaultInkSeriesID int
	if err := q.QueryRow(`SELECT COALESCE(p.product_series_id, 0), COALESCE(p.color_code, ''), COALESCE(p.color_name, ''),
		COALESCE(ps.default_ink_series_id, 0)
		FROM products p LEFT JOIN product_series ps ON ps.id = p.product_series_id
		WHERE p.id = ?`, productID).
		Scan(&result.ProductSeriesID, &result.ColorCode, &result.ColorName, &defaultInkSeriesID); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("产品不存在")
		}
		return nil, err
	}

	result.InkSeriesID = inkSeriesID
	if result.InkSeriesID <= 0 {
		result.InkSeriesID = defaultInkSeriesID
	}
	if result.InkSeriesID > 0 {
		var status int
		if err := q.QueryRow(`SELECT code, name, status FROM ink_series WHERE id = ?`, result.InkSeriesID).
			Scan(&result.InkSeriesCode, &result.InkSeriesName, &status); err != nil {
			if err == sql.ErrNoRows {
				return nil, fmt.Errorf("墨水系列不存在")
			}
			return nil, err
		}
		if status != 1 {
			return nil, fmt.Errorf("墨水系列已停用，不能用于产品 BOM")
		}
		if result.ProductSeriesID > 0 {
			var allowed int
			if err := q.QueryRow(`SELECT COUNT(*) FROM product_series_ink_series WHERE product_series_id = ? AND ink_series_id = ?`,
				result.ProductSeriesID, result.InkSeriesID).Scan(&allowed); err != nil {
				return nil, err
			}
			if allowed == 0 {
				return nil, fmt.Errorf("该墨水系列未加入当前产品系列的允许列表")
			}
		}
	}
	if result.ProductSeriesID <= 0 || result.ColorCode == "" || result.InkSeriesID <= 0 {
		return result, nil
	}

	var defaultQty float64
	if err := q.QueryRow(`SELECT default_quantity FROM product_series_colors
		WHERE product_series_id = ? AND color_code = ?`, result.ProductSeriesID, result.ColorCode).Scan(&defaultQty); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("产品颜色「%s」未在产品系列中配置", result.ColorCode)
		}
		return nil, err
	}
	if defaultQty <= 0 {
		return nil, fmt.Errorf("产品颜色「%s」的默认墨水用量必须大于 0", result.ColorCode)
	}
	rawID, mappedCode, mappedName, mappedSlot, err := findInkSeriesColor(q, result.InkSeriesID, result.ColorCode, 0)
	if err != nil {
		return nil, fmt.Errorf("产品颜色「%s」无法匹配墨水系列 %s: %w", result.ColorCode, result.InkSeriesCode, err)
	}
	line := BOMLine{
		RawMaterialID: rawID, Quantity: defaultQty, ComponentRole: "ink",
		ColorCode: mappedCode, ColorName: mappedName, ColorSlot: mappedSlot, SourceType: "ink_series",
	}
	if err := fillRawMaterialLine(q, &line); err != nil {
		return nil, err
	}
	result.Items = []BOMLine{line}
	return result, nil
}

// ResolveProductBOMTx 按产品、产品系列公共 BOM 和实际墨水系列解析最终 BOM。
func ResolveProductBOMTx(q queryer, productID, inkSeriesID int) ([]BOMLine, int, error) {
	inkBOM, err := getProductInkBOM(q, productID, inkSeriesID)
	if err != nil {
		return nil, 0, err
	}

	lines := make(map[int]BOMLine)
	if inkBOM.ProductSeriesID > 0 {
		common, err := seriesCommonBOMTx(q, inkBOM.ProductSeriesID)
		if err != nil {
			return nil, 0, err
		}
		for _, line := range common {
			lines[line.RawMaterialID] = line
		}
	}
	productLines, err := productBOMLinesTx(q, productID)
	if err != nil {
		return nil, 0, err
	}
	for _, line := range productLines {
		lines[line.RawMaterialID] = line
	}

	// 产品系列颜色已有自动墨水时，自动墨水是唯一来源。
	// 清除历史专属 BOM 中误加的墨水行，避免同一产品重复耗用两份墨水。
	if len(inkBOM.Items) > 0 {
		for rawID, line := range lines {
			if strings.TrimSpace(line.ComponentRole) == "ink" {
				delete(lines, rawID)
			}
		}
		for _, line := range inkBOM.Items {
			lines[line.RawMaterialID] = line
		}
	}

	result := make([]BOMLine, 0, len(lines))
	for _, line := range lines {
		role := strings.TrimSpace(line.ComponentRole)
		if role == "" {
			role = "common"
		}
		if line.ColorCode == "" && role == "ink" {
			line.ColorCode = inkBOM.ColorCode
			line.ColorName = inkBOM.ColorName
		}
		if role == "ink" && inkBOM.InkSeriesID > 0 && line.SourceType != "ink_series" {
			rawID, mappedCode, mappedName, mappedSlot, err := findInkSeriesColor(q, inkBOM.InkSeriesID, line.ColorCode, line.ColorSlot)
			if err != nil {
				return nil, 0, fmt.Errorf("产品颜色「%s」无法匹配墨水系列 %s: %w", line.ColorCode, inkBOM.InkSeriesCode, err)
			}
			line.RawMaterialID = rawID
			line.ColorCode = mappedCode
			line.ColorName = mappedName
			line.ColorSlot = mappedSlot
			line.SourceType = "ink_series"
			if err := fillRawMaterialLine(q, &line); err != nil {
				return nil, 0, err
			}
		}
		result = append(result, line)
	}
	return result, inkBOM.InkSeriesID, nil
}

func seriesCommonBOMTx(q queryer, seriesID int) ([]BOMLine, error) {
	rows, err := q.Query(`SELECT psbi.raw_material_id, rm.name, COALESCE(rm.spec, ''), COALESCE(rm.unit, ''),
		psbi.quantity, psbi.component_role, psbi.color_code, COALESCE(rm.color_name, ''), psbi.color_slot, rm.material_category
		FROM product_series_bom_items psbi JOIN raw_materials rm ON rm.id = psbi.raw_material_id
		WHERE psbi.product_series_id = ? ORDER BY psbi.id`, seriesID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type scannedLine struct {
		line     BOMLine
		category string
	}
	var scanned []scannedLine
	for rows.Next() {
		var item scannedLine
		if err := rows.Scan(&item.line.RawMaterialID, &item.line.RawMaterialName, &item.line.Spec, &item.line.Unit,
			&item.line.Quantity, &item.line.ComponentRole, &item.line.ColorCode, &item.line.ColorName, &item.line.ColorSlot, &item.category); err != nil {
			return nil, err
		}
		scanned = append(scanned, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// applyInkMaterialLine 会再次查询数据库，必须先关闭上面的结果集，避免同一连接出现 busy buffer。
	if err := rows.Close(); err != nil {
		return nil, err
	}

	result := make([]BOMLine, 0, len(scanned))
	for _, item := range scanned {
		line := item.line
		if err := applyInkMaterialLine(q, &line, item.category); err != nil {
			return nil, err
		}
		line.SourceType = "series"
		result = append(result, line)
	}
	return result, nil
}

func productBOMLinesTx(q queryer, productID int) ([]BOMLine, error) {
	rows, err := q.Query(`SELECT pb.raw_material_id, rm.name, COALESCE(rm.spec, ''), COALESCE(rm.unit, ''),
		pb.quantity, COALESCE(rm.material_category, 'other'), COALESCE(rm.color_code, ''), COALESCE(rm.color_name, ''), COALESCE(rm.color_slot, 0)
		FROM product_bom pb JOIN raw_materials rm ON rm.id = pb.raw_material_id
		WHERE pb.product_id = ? ORDER BY pb.id`, productID)
	if err != nil {
		return nil, err
	}
	type scannedLine struct {
		line     BOMLine
		category string
	}
	var scanned []scannedLine
	for rows.Next() {
		var item scannedLine
		if err := rows.Scan(&item.line.RawMaterialID, &item.line.RawMaterialName, &item.line.Spec, &item.line.Unit,
			&item.line.Quantity, &item.category, &item.line.ColorCode, &item.line.ColorName, &item.line.ColorSlot); err != nil {
			rows.Close()
			return nil, err
		}
		scanned = append(scanned, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	// applyInkMaterialLine 会再次查询数据库，必须先关闭上方结果集，
	// 否则同一事务连接会出现 busy buffer 并最终报 driver: bad connection。
	if err := rows.Close(); err != nil {
		return nil, err
	}

	result := make([]BOMLine, 0, len(scanned))
	for _, item := range scanned {
		line := item.line
		if err := applyInkMaterialLine(q, &line, item.category); err != nil {
			return nil, err
		}
		line.SourceType = "product"
		result = append(result, line)
	}
	return result, nil
}

func fillRawMaterialLine(q queryer, line *BOMLine) error {
	return q.QueryRow(`SELECT rm.name, COALESCE(rm.spec, ''), COALESCE(rm.unit, ''), COALESCE(rm.color_name, ''), COALESCE(rm.color_slot, 0)
		FROM raw_materials rm WHERE rm.id = ?`, line.RawMaterialID).
		Scan(&line.RawMaterialName, &line.Spec, &line.Unit, &line.ColorName, &line.ColorSlot)
}

// NormalizeCustomBOMTx 校验客户自定义 BOM，并补齐原材料名称、单位和角色。
func NormalizeCustomBOMTx(q queryer, productID, inkSeriesID int, items []BOMInputItem) ([]BOMLine, error) {
	merged := make(map[int]BOMLine)
	for i, item := range items {
		if item.RawMaterialID <= 0 || item.Quantity <= 0 {
			return nil, fmt.Errorf("BOM 第 %d 行原材料和用量不能为空", i+1)
		}
		var name, spec, unit, category, colorCode, colorName string
		var colorSlot int
		if err := q.QueryRow(`SELECT name, COALESCE(spec, ''), COALESCE(unit, ''), COALESCE(material_category, 'other'),
			COALESCE(color_code, ''), COALESCE(color_name, ''), COALESCE(color_slot, 0)
			FROM raw_materials WHERE id = ?`, item.RawMaterialID).Scan(&name, &spec, &unit, &category, &colorCode, &colorName, &colorSlot); err != nil {
			return nil, fmt.Errorf("BOM 第 %d 行原材料不存在", i+1)
		}
		role := strings.TrimSpace(item.ComponentRole)
		if role == "" {
			role = roleForCategory(category)
		}
		if item.ColorCode != "" {
			colorCode = item.ColorCode
		}
		if item.ColorSlot > 0 {
			colorSlot = item.ColorSlot
		}
		line := BOMLine{
			RawMaterialID: item.RawMaterialID, RawMaterialName: name, Spec: spec, Unit: unit,
			Quantity: item.Quantity, ComponentRole: role, ColorCode: colorCode, ColorName: colorName,
			ColorSlot: colorSlot, SourceType: BOMSourceCustom,
		}
		if err := applyInkMaterialLine(q, &line, category); err != nil {
			return nil, err
		}
		if old, ok := merged[item.RawMaterialID]; ok {
			old.Quantity += line.Quantity
			merged[item.RawMaterialID] = old
		} else {
			merged[item.RawMaterialID] = line
		}
	}
	if len(merged) == 0 {
		return nil, fmt.Errorf("BOM 至少需要一行原材料")
	}
	result := make([]BOMLine, 0, len(merged))
	for _, line := range merged {
		result = append(result, line)
	}
	return result, nil
}

func InsertOrderItemBOMSnapshotTx(tx *sql.Tx, orderID, orderItemID, productID, inkSeriesID int, orderQuantity float64, lines []BOMLine, sourceType string) error {
	if _, err := tx.Exec(`DELETE FROM order_item_bom_snapshot WHERE order_item_id = ?`, orderItemID); err != nil {
		return err
	}
	for _, line := range lines {
		if line.RawMaterialID <= 0 || line.Quantity <= 0 {
			return fmt.Errorf("订单 BOM 行无效")
		}
		if _, err := tx.Exec(`INSERT INTO order_item_bom_snapshot
			(order_id, order_item_id, product_id, ink_series_id, raw_material_id, quantity_per_unit, planned_quantity, component_role, color_code, color_name, source_type)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			orderID, orderItemID, productID, inkSeriesID, line.RawMaterialID, line.Quantity, line.Quantity*orderQuantity,
			line.ComponentRole, line.ColorCode, line.ColorName, sourceType); err != nil {
			return err
		}
	}
	return nil
}

func GetOrderItemBOMSnapshot(orderItemID int) ([]OrderItemBOMLine, error) {
	return getOrderItemBOMSnapshot(queryer(DB), orderItemID)
}

func GetOrderItemBOMSnapshotTx(tx *sql.Tx, orderItemID int) ([]OrderItemBOMLine, error) {
	return getOrderItemBOMSnapshot(tx, orderItemID)
}

func getOrderItemBOMSnapshot(q queryer, orderItemID int) ([]OrderItemBOMLine, error) {
	rows, err := q.Query(`SELECT s.id, s.order_id, s.order_item_id, s.product_id, s.ink_series_id,
		s.raw_material_id, rm.name, COALESCE(rm.spec, ''), COALESCE(rm.unit, ''),
		s.quantity_per_unit, s.planned_quantity, s.component_role, s.color_code, s.color_name, s.source_type
		FROM order_item_bom_snapshot s JOIN raw_materials rm ON rm.id = s.raw_material_id
		WHERE s.order_item_id = ? ORDER BY s.id`, orderItemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []OrderItemBOMLine
	for rows.Next() {
		var line OrderItemBOMLine
		if err := rows.Scan(&line.ID, &line.OrderID, &line.OrderItemID, &line.ProductID, &line.InkSeriesID,
			&line.RawMaterialID, &line.RawMaterialName, &line.Spec, &line.Unit,
			&line.QuantityPerUnit, &line.PlannedQuantity, &line.ComponentRole, &line.ColorCode, &line.ColorName, &line.SourceType); err != nil {
			return nil, err
		}
		result = append(result, line)
	}
	return result, rows.Err()
}

func RecordProductionBOMUsageTx(tx *sql.Tx, productionNo string, orderID, orderItemID, productID int, rawMaterialID int, planned, actual, unitCost, totalCost float64, userID int) error {
	_, err := tx.Exec(`INSERT INTO production_bom_usage
		(production_no, order_id, order_item_id, product_id, raw_material_id, planned_quantity, actual_quantity, unit_cost, total_cost, created_by_user_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		productionNo, orderID, orderItemID, productID, rawMaterialID, planned, actual, unitCost, totalCost, userID)
	return err
}

func RecordBOMChangeLog(actionType, scopeType string, scopeID int, source, target, details string, userID int) error {
	_, err := DB.Exec(`INSERT INTO bom_change_logs (action_type, scope_type, scope_id, source_value, target_value, details, created_by_user_id)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, actionType, scopeType, scopeID, source, target, details, userID)
	return err
}

type BatchInkSeriesReplaceResult struct {
	AffectedSeriesIDs []int `json:"affected_series_ids"`
	AffectedCount     int   `json:"affected_count"`
}

// BatchReplaceProductSeriesInkSeries 将产品系列允许使用的源墨水系列替换为目标墨水系列。
// 只更新默认模板关系，不修改已生成的订单 BOM 快照。
func BatchReplaceProductSeriesInkSeries(sourceInkSeriesID, targetInkSeriesID, productSeriesID int, reason string, userID int) (BatchInkSeriesReplaceResult, error) {
	var result BatchInkSeriesReplaceResult
	tx, err := DB.Begin()
	if err != nil {
		return result, err
	}
	defer tx.Rollback()

	query := `SELECT DISTINCT psi.product_series_id
		FROM product_series_ink_series psi
		WHERE psi.ink_series_id = ?`
	args := []interface{}{sourceInkSeriesID}
	if productSeriesID > 0 {
		query += ` AND psi.product_series_id = ?`
		args = append(args, productSeriesID)
	}
	rows, err := tx.Query(query+" ORDER BY psi.product_series_id", args...)
	if err != nil {
		return result, err
	}
	var seriesIDs []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return result, err
		}
		seriesIDs = append(seriesIDs, id)
	}
	if err := rows.Close(); err != nil {
		return result, err
	}
	if len(seriesIDs) == 0 {
		return result, fmt.Errorf("没有找到使用源墨水系列的产品系列")
	}

	for _, seriesID := range seriesIDs {
		rows, err := tx.Query(`SELECT color_code, color_name, slot_no FROM product_series_colors
			WHERE product_series_id = ? ORDER BY slot_no, id`, seriesID)
		if err != nil {
			return result, err
		}
		type colorNeed struct {
			code string
			name string
			slot int
		}
		var needs []colorNeed
		for rows.Next() {
			var n colorNeed
			if err := rows.Scan(&n.code, &n.name, &n.slot); err != nil {
				rows.Close()
				return result, err
			}
			needs = append(needs, n)
		}
		if err := rows.Close(); err != nil {
			return result, err
		}
		for _, n := range needs {
			var count int
			if err := tx.QueryRow(`SELECT COUNT(*) FROM ink_series_colors WHERE ink_series_id = ? AND (color_code = ? OR slot_no = ?)`,
				targetInkSeriesID, n.code, n.slot).Scan(&count); err != nil {
				return result, err
			}
			if count == 0 {
				return result, fmt.Errorf("产品系列 ID %d 的颜色 %s 在目标墨水系列中未配置", seriesID, n.code)
			}
		}
		if _, err := tx.Exec(`DELETE FROM product_series_ink_series WHERE product_series_id = ? AND ink_series_id = ?`, seriesID, sourceInkSeriesID); err != nil {
			return result, err
		}
		if _, err := tx.Exec(`INSERT IGNORE INTO product_series_ink_series (product_series_id, ink_series_id) VALUES (?, ?)`, seriesID, targetInkSeriesID); err != nil {
			return result, err
		}
		if _, err := tx.Exec(`UPDATE product_series SET default_ink_series_id = ? WHERE id = ? AND default_ink_series_id = ?`, targetInkSeriesID, seriesID, sourceInkSeriesID); err != nil {
			return result, err
		}
		if err := CaptureProductSeriesVersionTx(tx, seriesID, "batch_replace", reason, userID); err != nil {
			return result, err
		}
		result.AffectedSeriesIDs = append(result.AffectedSeriesIDs, seriesID)
	}
	result.AffectedCount = len(result.AffectedSeriesIDs)
	details, _ := json.Marshal(result)
	if _, err := tx.Exec(`INSERT INTO bom_change_logs (action_type, scope_type, scope_id, source_value, target_value, details, created_by_user_id)
		VALUES ('replace_ink_series', 'product_series', ?, ?, ?, ?, 0)`,
		productSeriesID, fmt.Sprintf("ink_series:%d", sourceInkSeriesID), fmt.Sprintf("ink_series:%d", targetInkSeriesID), string(details)); err != nil {
		return result, err
	}
	if err := tx.Commit(); err != nil {
		return result, err
	}
	return result, nil
}

// RawDemandFromOpenOrderBOM 按订单明细 BOM 快照计算未覆盖的原材料需求。
// 先用未占用的成品库存抵扣订单数量，再按剩余数量展开 BOM。
func RawDemandFromOpenOrderBOM() (map[int]float64, error) {
	result := make(map[int]float64)
	available := make(map[int]float64)
	rows, err := DB.Query(`SELECT p.id, GREATEST(p.stock - COALESCE(r.reserved, 0), 0)
		FROM products p LEFT JOIN (
			SELECT item_id, SUM(quantity - consumed_quantity - released_quantity) AS reserved
			FROM inventory_reservations WHERE item_type = 'product' AND status = 'active'
			GROUP BY item_id
		) r ON r.item_id = p.id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var productID int
		var qty float64
		if err := rows.Scan(&productID, &qty); err != nil {
			rows.Close()
			return nil, err
		}
		available[productID] = qty
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}

	type openItem struct {
		ID           int
		ProductID    int
		Quantity     float64
		Shipped      float64
		ItemReserved float64
	}
	rows, err = DB.Query(`SELECT oi.id, oi.product_id, oi.quantity,
		COALESCE(shipped.qty, 0), COALESCE(reserved.qty, 0)
		FROM order_items oi
		JOIN orders o ON o.id = oi.order_id
		LEFT JOIN (
			SELECT order_item_id, SUM(quantity) AS qty FROM product_outbound_items
			WHERE order_item_id > 0 GROUP BY order_item_id
		) shipped ON shipped.order_item_id = oi.id
		LEFT JOIN (
			SELECT order_item_id, SUM(quantity - consumed_quantity - released_quantity) AS qty
			FROM inventory_reservations WHERE item_type = 'product' AND status = 'active'
			GROUP BY order_item_id
		) reserved ON reserved.order_item_id = oi.id
		WHERE o.status IN (0, 1, 2)
		ORDER BY COALESCE(o.order_date, DATE(o.created_at)), o.id, oi.id`)
	if err != nil {
		return nil, err
	}
	var items []openItem
	for rows.Next() {
		var item openItem
		if err := rows.Scan(&item.ID, &item.ProductID, &item.Quantity, &item.Shipped, &item.ItemReserved); err != nil {
			rows.Close()
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}

	productBOMCache := make(map[int][]BOMLine)
	for _, item := range items {
		remaining := item.Quantity - item.Shipped - item.ItemReserved
		if remaining <= 0.0005 {
			continue
		}
		covered := available[item.ProductID]
		if covered > remaining {
			covered = remaining
		}
		if covered > 0 {
			remaining -= covered
			available[item.ProductID] -= covered
		}
		if remaining <= 0.0005 {
			continue
		}
		lines, err := GetOrderItemBOMSnapshot(item.ID)
		if err != nil {
			return nil, err
		}
		if len(lines) == 0 {
			cached, ok := productBOMCache[item.ProductID]
			if !ok {
				cached, err = productBOMLinesTx(DB, item.ProductID)
				if err != nil {
					return nil, err
				}
				productBOMCache[item.ProductID] = cached
			}
			for _, line := range cached {
				result[line.RawMaterialID] += line.Quantity * remaining
			}
			continue
		}
		for _, line := range lines {
			result[line.RawMaterialID] += line.QuantityPerUnit * remaining
		}
	}
	for rawID, qty := range result {
		result[rawID] = canonicalQty(qty)
	}
	return result, nil
}

// UpdateProductSeries 修改系列资料、颜色名称/代码、允许墨水系列和状态。
// 已生成产品的颜色代码和名称会同步更新；历史订单 BOM 快照不受影响。
func UpdateProductSeries(id int, code, name string, defaultInkSeriesID, status int, colors []ProductSeriesColor, allowedInkSeriesIDs []int, userID int, reason string) error {
	code = strings.TrimSpace(code)
	name = strings.TrimSpace(name)
	if id <= 0 || code == "" {
		return fmt.Errorf("产品系列ID和编码不能为空")
	}
	if status != 0 && status != 1 {
		status = 1
	}
	tx, err := DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var oldCode string
	var oldColorCount int
	if err := tx.QueryRow(`SELECT code, color_count FROM product_series WHERE id = ? FOR UPDATE`, id).Scan(&oldCode, &oldColorCount); err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("产品系列不存在")
		}
		return err
	}
	if len(colors) != oldColorCount {
		return fmt.Errorf("编辑时不能修改颜色数量，请保持 %d 个颜色槽位", oldColorCount)
	}
	oldColors := make(map[int]ProductSeriesColor)
	rows, err := tx.Query(`SELECT id, color_code, color_name, slot_no FROM product_series_colors WHERE product_series_id = ? FOR UPDATE`, id)
	if err != nil {
		return err
	}
	for rows.Next() {
		var c ProductSeriesColor
		if err := rows.Scan(&c.ID, &c.ColorCode, &c.ColorName, &c.SlotNo); err != nil {
			rows.Close()
			return err
		}
		oldColors[c.ID] = c
	}
	if err := rows.Close(); err != nil {
		return err
	}

	// 先写入临时槽位，保证颜色槽位整体重排时不会触发唯一索引冲突。
	for _, old := range oldColors {
		if _, err := tx.Exec(`UPDATE product_series_colors SET slot_no = -id WHERE id = ? AND product_series_id = ?`, old.ID, id); err != nil {
			return err
		}
	}

	seenCode := make(map[string]bool)
	seenSlot := make(map[int]bool)
	for i, color := range colors {
		color.ColorCode = normalizeBlackColorCode(color.ColorCode, color.ColorName)
		color.ColorName = strings.TrimSpace(color.ColorName)
		if color.ColorCode == "" || color.SlotNo <= 0 {
			return fmt.Errorf("第 %d 个颜色代码或槽位无效", i+1)
		}
		if seenCode[color.ColorCode] || seenSlot[color.SlotNo] {
			return fmt.Errorf("颜色代码或槽位重复")
		}
		seenCode[color.ColorCode] = true
		seenSlot[color.SlotNo] = true
		old, ok := oldColors[color.ID]
		if !ok {
			return fmt.Errorf("颜色槽位不属于当前产品系列")
		}
		if color.DefaultQuantity <= 0 {
			color.DefaultQuantity = 1
		}
		if _, err := tx.Exec(`UPDATE product_series_colors SET color_code = ?, color_name = ?, slot_no = ?, default_quantity = ? WHERE id = ? AND product_series_id = ?`,
			color.ColorCode, color.ColorName, color.SlotNo, color.DefaultQuantity, color.ID, id); err != nil {
			return err
		}
		if old.ColorCode != color.ColorCode || old.ColorName != color.ColorName {
			newProductName := code + " " + color.ColorName
			oldNameByColorName := oldCode + " " + old.ColorName
			oldNameByColorCode := oldCode + " " + old.ColorCode
			if _, err := tx.Exec(`UPDATE products SET name = ?
				WHERE product_series_id = ? AND color_code = ? AND (name = ? OR name = ?)`,
				newProductName, id, old.ColorCode, oldNameByColorName, oldNameByColorCode); err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE products SET color_code = ?, color_name = ? WHERE product_series_id = ? AND color_code = ?`,
				color.ColorCode, color.ColorName, id, old.ColorCode); err != nil {
				return err
			}
		}
	}

	if defaultInkSeriesID > 0 {
		var exists int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM ink_series WHERE id = ?`, defaultInkSeriesID).Scan(&exists); err != nil {
			return err
		}
		if exists == 0 {
			return fmt.Errorf("默认墨水系列不存在")
		}
	}
	allowed := make(map[int]bool)
	for _, inkID := range allowedInkSeriesIDs {
		if inkID > 0 {
			allowed[inkID] = true
		}
	}
	if defaultInkSeriesID > 0 {
		allowed[defaultInkSeriesID] = true
	}
	if _, err := tx.Exec(`UPDATE product_series SET code = ?, name = ?, default_ink_series_id = ?, status = ? WHERE id = ?`,
		code, name, defaultInkSeriesID, status, id); err != nil {
		return fmt.Errorf("更新产品系列失败: %w", err)
	}
	if _, err := tx.Exec(`DELETE FROM product_series_ink_series WHERE product_series_id = ?`, id); err != nil {
		return err
	}
	for inkID := range allowed {
		if _, err := tx.Exec(`INSERT INTO product_series_ink_series (product_series_id, ink_series_id) VALUES (?, ?)`, id, inkID); err != nil {
			return err
		}
	}
	if oldCode != code {
		rows, err := tx.Query(`SELECT id, name FROM products WHERE product_series_id = ?`, id)
		if err != nil {
			return err
		}
		type productNameRow struct {
			ID   int
			Name string
		}
		var productNames []productNameRow
		for rows.Next() {
			var p productNameRow
			if err := rows.Scan(&p.ID, &p.Name); err != nil {
				rows.Close()
				return err
			}
			productNames = append(productNames, p)
		}
		if err := rows.Close(); err != nil {
			return err
		}
		for _, p := range productNames {
			if strings.HasPrefix(p.Name, oldCode+" ") {
				newName := code + strings.TrimPrefix(p.Name, oldCode)
				if _, err := tx.Exec(`UPDATE products SET name = ? WHERE id = ?`, newName, p.ID); err != nil {
					return err
				}
			}
		}
	}
	if err := CaptureProductSeriesVersionTx(tx, id, "update", reason, userID); err != nil {
		return err
	}
	return tx.Commit()
}

func SetProductSeriesStatus(id, status int) error {
	if id <= 0 || (status != 0 && status != 1) {
		return fmt.Errorf("产品系列ID或状态无效")
	}
	result, err := DB.Exec(`UPDATE product_series SET status = ? WHERE id = ?`, status, id)
	if err != nil {
		return err
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return fmt.Errorf("产品系列不存在")
	}
	return nil
}

// DeleteProductSeries 仅在系列及其生成产品完全未被业务引用时允许物理删除。
func DeleteProductSeries(id int) error {
	tx, err := DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM product_series WHERE id = ? FOR UPDATE`, id).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return fmt.Errorf("产品系列不存在")
	}
	checks := []struct {
		label string
		query string
	}{
		{"存在库存或占用", `SELECT COUNT(*) FROM products p WHERE p.product_series_id = ? AND (p.stock <> 0 OR EXISTS (SELECT 1 FROM inventory_reservations r WHERE r.item_type='product' AND r.item_id=p.id AND r.status='active'))`},
		{"存在订单引用", `SELECT COUNT(*) FROM order_items oi JOIN products p ON p.id=oi.product_id WHERE p.product_series_id = ?`},
		{"存在 BOM 引用", `SELECT COUNT(*) FROM product_bom pb JOIN products p ON p.id=pb.product_id WHERE p.product_series_id = ?`},
		{"存在库存流水", `SELECT COUNT(*) FROM stock_movements sm JOIN products p ON p.id=sm.item_id WHERE sm.item_type='product' AND p.product_series_id = ?`},
		{"存在出库记录", `SELECT COUNT(*) FROM product_outbound_items poi JOIN products p ON p.id=poi.product_id WHERE p.product_series_id = ?`},
		{"存在盘点记录", `SELECT COUNT(*) FROM stocktake_items si JOIN products p ON p.id=si.item_id WHERE si.item_type='product' AND p.product_series_id = ?`},
	}
	for _, check := range checks {
		var count int
		if err := tx.QueryRow(check.query, id).Scan(&count); err != nil {
			return err
		}
		if count > 0 {
			return fmt.Errorf("%s，不能删除，请改为停用", check.label)
		}
	}
	if _, err := tx.Exec(`DELETE FROM product_bom WHERE product_id IN (SELECT id FROM products WHERE product_series_id = ?)`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM products WHERE product_series_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM product_series_bom_items WHERE product_series_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM product_series_colors WHERE product_series_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM product_series_ink_series WHERE product_series_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM product_series WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

func SetInkSeriesStatus(id, status int) error {
	if id <= 0 || (status != 0 && status != 1) {
		return fmt.Errorf("墨水系列ID或状态无效")
	}
	result, err := DB.Exec(`UPDATE ink_series SET status = ? WHERE id = ?`, status, id)
	if err != nil {
		return err
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return fmt.Errorf("墨水系列不存在")
	}
	return nil
}

// DeleteInkSeries 仅在墨水系列没有被产品系列或订单引用时允许物理删除。
func DeleteInkSeries(id int) error {
	tx, err := DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM ink_series WHERE id = ? FOR UPDATE`, id).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return fmt.Errorf("墨水系列不存在")
	}
	checks := []struct {
		label string
		query string
	}{
		{"已被产品系列引用", `SELECT COUNT(*) FROM product_series_ink_series WHERE ink_series_id = ?`},
		{"被产品系列设为默认", `SELECT COUNT(*) FROM product_series WHERE default_ink_series_id = ?`},
		{"已被订单引用", `SELECT COUNT(*) FROM order_items WHERE ink_series_id = ?`},
		{"已被订单 BOM 快照引用", `SELECT COUNT(*) FROM order_item_bom_snapshot WHERE ink_series_id = ?`},
	}
	for _, check := range checks {
		var count int
		if err := tx.QueryRow(check.query, id).Scan(&count); err != nil {
			return err
		}
		if count > 0 {
			return fmt.Errorf("%s，不能删除，请改为停用", check.label)
		}
	}
	if _, err := tx.Exec(`DELETE FROM ink_series_colors WHERE ink_series_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM ink_series WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

type ProductSeriesVersion struct {
	ID              int       `json:"id"`
	ProductSeriesID int       `json:"product_series_id"`
	VersionNo       int       `json:"version_no"`
	ChangeType      string    `json:"change_type"`
	Reason          string    `json:"reason"`
	CreatedByUserID int       `json:"created_by_user_id"`
	CreatedAt       time.Time `json:"created_at"`
}

type productSeriesSnapshot struct {
	Code                string               `json:"code"`
	Name                string               `json:"name"`
	DefaultInkSeriesID  int                  `json:"default_ink_series_id"`
	Status              int                  `json:"status"`
	Colors              []ProductSeriesColor `json:"colors"`
	CommonBOM           []BOMLine            `json:"common_bom"`
	AllowedInkSeriesIDs []int                `json:"allowed_ink_series_ids"`
}

func CaptureProductSeriesVersionTx(tx *sql.Tx, seriesID int, changeType, reason string, userID int) error {
	var snapshot productSeriesSnapshot
	if err := tx.QueryRow(`SELECT code, name, default_ink_series_id, status FROM product_series WHERE id = ?`, seriesID).
		Scan(&snapshot.Code, &snapshot.Name, &snapshot.DefaultInkSeriesID, &snapshot.Status); err != nil {
		return err
	}
	rows, err := tx.Query(`SELECT id, product_series_id, color_code, color_name, slot_no, default_quantity FROM product_series_colors WHERE product_series_id = ? ORDER BY slot_no, id`, seriesID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var c ProductSeriesColor
		if err := rows.Scan(&c.ID, &c.ProductSeriesID, &c.ColorCode, &c.ColorName, &c.SlotNo, &c.DefaultQuantity); err != nil {
			rows.Close()
			return err
		}
		snapshot.Colors = append(snapshot.Colors, c)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	snapshot.CommonBOM, err = seriesCommonBOMTx(tx, seriesID)
	if err != nil {
		return err
	}
	rows, err = tx.Query(`SELECT ink_series_id FROM product_series_ink_series WHERE product_series_id = ? ORDER BY ink_series_id`, seriesID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var inkID int
		if err := rows.Scan(&inkID); err != nil {
			rows.Close()
			return err
		}
		snapshot.AllowedInkSeriesIDs = append(snapshot.AllowedInkSeriesIDs, inkID)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	data, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	var versionNo int
	if err := tx.QueryRow(`SELECT COALESCE(MAX(version_no), 0) + 1 FROM product_series_versions WHERE product_series_id = ?`, seriesID).Scan(&versionNo); err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO product_series_versions
		(product_series_id, version_no, change_type, reason, snapshot_json, created_by_user_id)
		VALUES (?, ?, ?, ?, ?, ?)`, seriesID, versionNo, changeType, reason, string(data), userID)
	return err
}

func ListProductSeriesVersions(seriesID int) ([]ProductSeriesVersion, error) {
	rows, err := DB.Query(`SELECT id, product_series_id, version_no, change_type, reason, created_by_user_id, created_at
		FROM product_series_versions WHERE product_series_id = ? ORDER BY version_no DESC`, seriesID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []ProductSeriesVersion
	for rows.Next() {
		var item ProductSeriesVersion
		if err := rows.Scan(&item.ID, &item.ProductSeriesID, &item.VersionNo, &item.ChangeType, &item.Reason, &item.CreatedByUserID, &item.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

type OrderItemBOMVersion struct {
	ID              int       `json:"id"`
	OrderID         int       `json:"order_id"`
	OrderItemID     int       `json:"order_item_id"`
	VersionNo       int       `json:"version_no"`
	Reason          string    `json:"reason"`
	CreatedByUserID int       `json:"created_by_user_id"`
	CreatedAt       time.Time `json:"created_at"`
}

type BOMDemandDiffLine struct {
	RawMaterialID   int     `json:"raw_material_id"`
	RawMaterialName string  `json:"raw_material_name"`
	Spec            string  `json:"spec"`
	Unit            string  `json:"unit"`
	BeforeQuantity  float64 `json:"before_quantity"`
	AfterQuantity   float64 `json:"after_quantity"`
	Difference      float64 `json:"difference"`
}

func CaptureOrderItemBOMVersionTx(tx *sql.Tx, orderID, orderItemID int, reason string, userID int, lines []BOMLine) error {
	if len(lines) == 0 {
		return nil
	}
	data, err := json.Marshal(lines)
	if err != nil {
		return err
	}
	var versionNo int
	if err := tx.QueryRow(`SELECT COALESCE(MAX(version_no), 0) + 1 FROM order_item_bom_versions WHERE order_item_id = ?`, orderItemID).Scan(&versionNo); err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO order_item_bom_versions
		(order_id, order_item_id, version_no, reason, snapshot_json, created_by_user_id)
		VALUES (?, ?, ?, ?, ?, ?)`, orderID, orderItemID, versionNo, reason, string(data), userID)
	return err
}

func ListOrderItemBOMVersions(orderItemID int) ([]OrderItemBOMVersion, error) {
	rows, err := DB.Query(`SELECT id, order_id, order_item_id, version_no, reason, created_by_user_id, created_at
		FROM order_item_bom_versions WHERE order_item_id = ? ORDER BY version_no DESC`, orderItemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []OrderItemBOMVersion
	for rows.Next() {
		var item OrderItemBOMVersion
		if err := rows.Scan(&item.ID, &item.OrderID, &item.OrderItemID, &item.VersionNo, &item.Reason, &item.CreatedByUserID, &item.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func revisionDiff(q queryer, orderItemID int, newLines []BOMLine) ([]BOMDemandDiffLine, error) {
	var orderQuantity float64
	if err := q.QueryRow(`SELECT quantity FROM order_items WHERE id = ?`, orderItemID).Scan(&orderQuantity); err != nil {
		return nil, err
	}
	oldLines, err := getOrderItemBOMSnapshot(q, orderItemID)
	if err != nil {
		return nil, err
	}
	beforeLines := make([]BOMLine, 0, len(oldLines))
	for _, line := range oldLines {
		beforeLines = append(beforeLines, BOMLine{
			RawMaterialID: line.RawMaterialID, RawMaterialName: line.RawMaterialName,
			Spec: line.Spec, Unit: line.Unit, Quantity: line.QuantityPerUnit,
		})
	}
	return calculateBOMDemandDiff(orderQuantity, beforeLines, newLines), nil
}

func calculateBOMDemandDiff(orderQuantity float64, beforeLines, afterLines []BOMLine) []BOMDemandDiffLine {
	before := make(map[int]BOMLine)
	after := make(map[int]BOMLine)
	for _, line := range beforeLines {
		before[line.RawMaterialID] = line
	}
	for _, line := range afterLines {
		after[line.RawMaterialID] = line
	}
	ids := make(map[int]bool)
	for id := range before {
		ids[id] = true
	}
	for id := range after {
		ids[id] = true
	}
	result := make([]BOMDemandDiffLine, 0, len(ids))
	for id := range ids {
		beforeLine := before[id]
		afterLine := after[id]
		diff := BOMDemandDiffLine{
			RawMaterialID:   id,
			RawMaterialName: firstNonEmpty(afterLine.RawMaterialName, beforeLine.RawMaterialName),
			Spec:            firstNonEmpty(afterLine.Spec, beforeLine.Spec),
			Unit:            firstNonEmpty(afterLine.Unit, beforeLine.Unit),
			BeforeQuantity:  beforeLine.Quantity * orderQuantity,
			AfterQuantity:   afterLine.Quantity * orderQuantity,
		}
		diff.Difference = diff.AfterQuantity - diff.BeforeQuantity
		if math.Abs(diff.Difference) > 0.0005 {
			result = append(result, diff)
		}
	}
	return result
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func PreviewOrderItemBOMRevision(orderItemID int, items []BOMInputItem) ([]BOMDemandDiffLine, error) {
	var productID, inkSeriesID int
	if err := DB.QueryRow(`SELECT product_id, ink_series_id FROM order_items WHERE id = ?`, orderItemID).Scan(&productID, &inkSeriesID); err != nil {
		return nil, err
	}
	newLines, err := NormalizeCustomBOMTx(DB, productID, inkSeriesID, items)
	if err != nil {
		return nil, err
	}
	return revisionDiff(DB, orderItemID, newLines)
}

func ReviseOrderItemBOM(orderItemID int, items []BOMInputItem, reason string, userID int, allowFullBOM bool) ([]BOMDemandDiffLine, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, fmt.Errorf("请填写 BOM 变更原因")
	}
	tx, err := DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var orderID, productID, inkSeriesID, orderStatus int
	var orderQuantity float64
	if err := tx.QueryRow(`SELECT oi.order_id, oi.product_id, oi.quantity, oi.ink_series_id, o.status
		FROM order_items oi JOIN orders o ON o.id = oi.order_id
		WHERE oi.id = ? FOR UPDATE`, orderItemID).
		Scan(&orderID, &productID, &orderQuantity, &inkSeriesID, &orderStatus); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("订单明细不存在")
		}
		return nil, err
	}
	if orderStatus == 3 || orderStatus == 4 {
		return nil, fmt.Errorf("已发货或已取消订单不能变更 BOM")
	}
	var productionCount int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM production_bom_usage WHERE order_item_id = ?`, orderItemID).Scan(&productionCount); err != nil {
		return nil, err
	}
	if productionCount > 0 {
		return nil, fmt.Errorf("该订单明细已经开始生产，不能变更 BOM")
	}
	newLines, err := NormalizeCustomBOMTx(tx, productID, inkSeriesID, items)
	if err != nil {
		return nil, err
	}
	if !allowFullBOM {
		defaultLines, _, resolveErr := ResolveProductBOMTx(tx, productID, inkSeriesID)
		if resolveErr != nil {
			return nil, resolveErr
		}
		if err := ValidateInkOnlyCustomBOM(defaultLines, newLines); err != nil {
			return nil, err
		}
	}
	diff, err := revisionDiff(tx, orderItemID, newLines)
	if err != nil {
		return nil, err
	}
	if err := InsertOrderItemBOMSnapshotTx(tx, orderID, orderItemID, productID, inkSeriesID, orderQuantity, newLines, BOMSourceCustom); err != nil {
		return nil, err
	}
	if err := CaptureOrderItemBOMVersionTx(tx, orderID, orderItemID, reason, userID, newLines); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`INSERT INTO bom_change_logs (action_type, scope_type, scope_id, source_value, target_value, details, created_by_user_id)
		VALUES ('order_bom_revision', 'order_item', ?, '', ?, ?, ?)`,
		orderItemID, reason, mustJSON(diff), userID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return diff, nil
}

func mustJSON(value interface{}) string {
	data, _ := json.Marshal(value)
	return string(data)
}

func RollbackProductSeriesVersion(versionID, userID int, reason string) error {
	if versionID <= 0 {
		return fmt.Errorf("版本ID无效")
	}
	if strings.TrimSpace(reason) == "" {
		reason = "回滚产品系列 BOM 版本"
	}
	tx, err := DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var seriesID int
	var rawSnapshot string
	if err := tx.QueryRow(`SELECT product_series_id, snapshot_json FROM product_series_versions WHERE id = ? FOR UPDATE`, versionID).Scan(&seriesID, &rawSnapshot); err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("版本不存在")
		}
		return err
	}
	var snapshot productSeriesSnapshot
	if err := json.Unmarshal([]byte(rawSnapshot), &snapshot); err != nil {
		return err
	}
	var currentCode string
	if err := tx.QueryRow(`SELECT code FROM product_series WHERE id = ? FOR UPDATE`, seriesID).Scan(&currentCode); err != nil {
		return err
	}
	type currentColor struct {
		ID   int
		Code string
		Name string
	}
	currentBySlot := make(map[int]currentColor)
	rows, err := tx.Query(`SELECT id, color_code, color_name, slot_no FROM product_series_colors WHERE product_series_id = ? FOR UPDATE`, seriesID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var c currentColor
		var slot int
		if err := rows.Scan(&c.ID, &c.Code, &c.Name, &slot); err != nil {
			rows.Close()
			return err
		}
		currentBySlot[slot] = c
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, color := range snapshot.Colors {
		current, ok := currentBySlot[color.SlotNo]
		if !ok {
			return fmt.Errorf("当前颜色槽位与版本不兼容")
		}
		if _, err := tx.Exec(`UPDATE product_series_colors SET color_code = ?, color_name = ?, default_quantity = ? WHERE id = ?`,
			color.ColorCode, color.ColorName, color.DefaultQuantity, current.ID); err != nil {
			return err
		}
		newProductName := snapshot.Code + " " + color.ColorName
		oldNameByColorName := currentCode + " " + current.Name
		oldNameByColorCode := currentCode + " " + current.Code
		if _, err := tx.Exec(`UPDATE products SET name = ? WHERE product_series_id = ? AND color_code = ? AND (name = ? OR name = ?)`,
			newProductName, seriesID, current.Code, oldNameByColorName, oldNameByColorCode); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE products SET color_code = ?, color_name = ? WHERE product_series_id = ? AND color_code = ?`,
			color.ColorCode, color.ColorName, seriesID, current.Code); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`UPDATE product_series SET code = ?, name = ?, default_ink_series_id = ?, status = ? WHERE id = ?`,
		snapshot.Code, snapshot.Name, snapshot.DefaultInkSeriesID, snapshot.Status, seriesID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM product_series_ink_series WHERE product_series_id = ?`, seriesID); err != nil {
		return err
	}
	for _, inkID := range snapshot.AllowedInkSeriesIDs {
		if _, err := tx.Exec(`INSERT INTO product_series_ink_series (product_series_id, ink_series_id) VALUES (?, ?)`, seriesID, inkID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`DELETE FROM product_series_bom_items WHERE product_series_id = ?`, seriesID); err != nil {
		return err
	}
	for _, item := range snapshot.CommonBOM {
		if _, err := tx.Exec(`INSERT INTO product_series_bom_items
			(product_series_id, raw_material_id, quantity, component_role, color_code, color_slot)
			VALUES (?, ?, ?, ?, ?, ?)`, seriesID, item.RawMaterialID, item.Quantity, item.ComponentRole, item.ColorCode, item.ColorSlot); err != nil {
			return err
		}
	}
	if err := CaptureProductSeriesVersionTx(tx, seriesID, "rollback", reason, userID); err != nil {
		return err
	}
	return tx.Commit()
}

// ValidateInkOnlyCustomBOM 限制普通销售只修改墨水行，公共/非墨水行必须与解析出的标准 BOM 一致。
func ValidateInkOnlyCustomBOM(defaultLines, customLines []BOMLine) error {
	defaultNonInk := make(map[int]float64)
	customNonInk := make(map[int]float64)
	for _, line := range defaultLines {
		if line.ComponentRole != "ink" {
			defaultNonInk[line.RawMaterialID] = line.Quantity
		}
	}
	for _, line := range customLines {
		if line.ComponentRole != "ink" {
			customNonInk[line.RawMaterialID] = line.Quantity
		}
	}
	for rawID, quantity := range defaultNonInk {
		customQty, ok := customNonInk[rawID]
		if !ok {
			return fmt.Errorf("普通销售不能删除公共 BOM 原材料 ID %d", rawID)
		}
		if math.Abs(customQty-quantity) > 0.0005 {
			return fmt.Errorf("普通销售不能修改公共 BOM 原材料 ID %d 的用量", rawID)
		}
	}
	for rawID := range customNonInk {
		if _, ok := defaultNonInk[rawID]; !ok {
			return fmt.Errorf("普通销售不能新增公共 BOM 原材料 ID %d", rawID)
		}
	}
	return nil
}

func backfillBOMVersions() error {
	rows, err := DB.Query(`SELECT ps.id FROM product_series ps
		LEFT JOIN product_series_versions psv ON psv.product_series_id = ps.id
		WHERE psv.id IS NULL`)
	if err != nil {
		return err
	}
	var seriesIDs []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		seriesIDs = append(seriesIDs, id)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, seriesID := range seriesIDs {
		tx, err := DB.Begin()
		if err != nil {
			return err
		}
		if err := CaptureProductSeriesVersionTx(tx, seriesID, "initial_backfill", "存量产品系列版本初始化", 0); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}

	rows, err = DB.Query(`SELECT DISTINCT s.order_item_id, s.order_id FROM order_item_bom_snapshot s
		LEFT JOIN order_item_bom_versions v ON v.order_item_id = s.order_item_id
		WHERE v.id IS NULL`)
	if err != nil {
		return err
	}
	type itemRef struct {
		OrderItemID int
		OrderID     int
	}
	var items []itemRef
	for rows.Next() {
		var item itemRef
		if err := rows.Scan(&item.OrderItemID, &item.OrderID); err != nil {
			rows.Close()
			return err
		}
		items = append(items, item)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, item := range items {
		tx, err := DB.Begin()
		if err != nil {
			return err
		}
		lines, err := getOrderItemBOMSnapshot(tx, item.OrderItemID)
		if err != nil {
			tx.Rollback()
			return err
		}
		bomLines := make([]BOMLine, 0, len(lines))
		for _, line := range lines {
			bomLines = append(bomLines, BOMLine{
				RawMaterialID: line.RawMaterialID, RawMaterialName: line.RawMaterialName,
				Spec: line.Spec, Unit: line.Unit, Quantity: line.QuantityPerUnit,
				ComponentRole: line.ComponentRole, ColorCode: line.ColorCode, ColorName: line.ColorName,
				SourceType: line.SourceType,
			})
		}
		if err := CaptureOrderItemBOMVersionTx(tx, item.OrderID, item.OrderItemID, "存量订单BOM初始化", 0, bomLines); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

type ProductSeriesProductBinding struct {
	ProductID int    `json:"product_id"`
	ColorCode string `json:"color_code"`
	ColorName string `json:"color_name"`
	ColorSlot int    `json:"color_slot"`
}

// BindProductsToProductSeries 将已有产品绑定到产品系列和颜色槽位。
// 已属于其他系列的产品默认拒绝绑定，避免误改库存产品归属。
func BindProductsToProductSeries(seriesID int, mappings []ProductSeriesProductBinding, userID int) error {
	if seriesID <= 0 || len(mappings) == 0 {
		return fmt.Errorf("产品系列和绑定产品不能为空")
	}
	tx, err := DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var status int
	if err := tx.QueryRow(`SELECT status FROM product_series WHERE id = ? FOR UPDATE`, seriesID).Scan(&status); err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("产品系列不存在")
		}
		return err
	}
	rows, err := tx.Query(`SELECT color_code, color_name, slot_no FROM product_series_colors WHERE product_series_id = ?`, seriesID)
	if err != nil {
		return err
	}
	type colorDef struct {
		Code string
		Name string
		Slot int
	}
	colorsByCode := make(map[string]colorDef)
	colorsBySlot := make(map[int]colorDef)
	for rows.Next() {
		var c colorDef
		if err := rows.Scan(&c.Code, &c.Name, &c.Slot); err != nil {
			rows.Close()
			return err
		}
		colorsByCode[c.Code] = c
		colorsBySlot[c.Slot] = c
	}
	if err := rows.Close(); err != nil {
		return err
	}
	seenProducts := make(map[int]bool)
	seenColors := make(map[string]bool)
	for _, mapping := range mappings {
		if mapping.ProductID <= 0 {
			return fmt.Errorf("产品ID无效")
		}
		if seenProducts[mapping.ProductID] {
			return fmt.Errorf("同一产品不能重复绑定")
		}
		color, ok := colorsByCode[mapping.ColorCode]
		if !ok {
			color, ok = colorsBySlot[mapping.ColorSlot]
		}
		if !ok {
			return fmt.Errorf("颜色槽位不属于当前产品系列")
		}
		if seenColors[color.Code] {
			return fmt.Errorf("同一颜色槽位不能重复绑定")
		}
		var currentSeries int
		if err := tx.QueryRow(`SELECT product_series_id FROM products WHERE id = ? FOR UPDATE`, mapping.ProductID).Scan(&currentSeries); err != nil {
			if err == sql.ErrNoRows {
				return fmt.Errorf("产品 ID %d 不存在", mapping.ProductID)
			}
			return err
		}
		if currentSeries != 0 && currentSeries != seriesID {
			return fmt.Errorf("产品 ID %d 已属于其他产品系列", mapping.ProductID)
		}
		if _, err := tx.Exec(`UPDATE products SET product_series_id = ?, color_code = ?, color_name = ? WHERE id = ?`,
			seriesID, color.Code, color.Name, mapping.ProductID); err != nil {
			return err
		}
		seenProducts[mapping.ProductID] = true
		seenColors[color.Code] = true
	}
	details, _ := json.Marshal(mappings)
	if _, err := tx.Exec(`INSERT INTO bom_change_logs (action_type, scope_type, scope_id, source_value, target_value, details, created_by_user_id)
		VALUES ('bind_existing_products', 'product_series', ?, '', '', ?, ?)`, seriesID, string(details), userID); err != nil {
		return err
	}
	return tx.Commit()
}
