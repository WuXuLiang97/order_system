package models

import (
	"fmt"
	"time"
)

type Product struct {
	ID                   int       `json:"id"`
	Name                 string    `json:"name"`
	Spec                 string    `json:"spec"`
	Unit                 string    `json:"unit"`
	Packaging            string    `json:"packaging"`
	Stock                float64   `json:"stock"`
	ReservedStock        float64   `json:"reserved_stock"`
	AvailableStock       float64   `json:"available_stock"`
	AvgCost              float64   `json:"avg_cost"`
	Price                float64   `json:"price"`
	ProductSeriesID      int       `json:"product_series_id"`
	ProductSeriesCode    string    `json:"product_series_code"`
	ProductSeriesName    string    `json:"product_series_name"`
	ColorCode            string    `json:"color_code"`
	ColorName            string    `json:"color_name"`
	DefaultInkSeriesID   int       `json:"default_ink_series_id"`
	DefaultInkSeriesName string    `json:"default_ink_series_name"`
	CreatedAt            time.Time `json:"created_at"`
}

const productSelect = `
	SELECT p.id, p.name, p.spec, p.unit, p.packaging, p.stock,
	       COALESCE(r.reserved, 0) AS reserved_stock,
	       p.stock - COALESCE(r.reserved, 0) AS available_stock,
	       p.avg_cost, p.price,
	       COALESCE(p.product_series_id, 0), COALESCE(ps.code, ''), COALESCE(ps.name, ''),
	       COALESCE(p.color_code, ''), COALESCE(p.color_name, ''),
	       COALESCE(ps.default_ink_series_id, 0), COALESCE(ins.name, ''),
	       p.created_at
	FROM products p
	LEFT JOIN product_series ps ON ps.id = p.product_series_id
	LEFT JOIN ink_series ins ON ins.id = ps.default_ink_series_id
	LEFT JOIN (
		SELECT item_id, SUM(quantity - consumed_quantity - released_quantity) AS reserved
		FROM inventory_reservations
		WHERE item_type = 'product' AND status = 'active'
		GROUP BY item_id
	) r ON r.item_id = p.id`

func scanProduct(scanner interface {
	Scan(dest ...interface{}) error
}) (*Product, error) {
	var p Product
	err := scanner.Scan(&p.ID, &p.Name, &p.Spec, &p.Unit, &p.Packaging, &p.Stock,
		&p.ReservedStock, &p.AvailableStock, &p.AvgCost, &p.Price,
		&p.ProductSeriesID, &p.ProductSeriesCode, &p.ProductSeriesName,
		&p.ColorCode, &p.ColorName, &p.DefaultInkSeriesID, &p.DefaultInkSeriesName, &p.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func GetAllProducts() ([]Product, error) {
	rows, err := DB.Query(productSelect + " ORDER BY p.id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var products []Product
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			return nil, err
		}
		products = append(products, *p)
	}
	return products, rows.Err()
}

func GetProductByID(id int) (*Product, error) {
	return scanProduct(DB.QueryRow(productSelect+" WHERE p.id = ?", id))
}

// AddProduct 保留旧调用入口，默认不设置产品系列和颜色。
func AddProduct(name, spec, unit, packaging string, stock int, price float64) (int64, error) {
	return AddProductWithConfig(name, spec, unit, packaging, stock, price, 0, "", "")
}

func AddProductWithConfig(name, spec, unit, packaging string, stock int, price float64, productSeriesID int, colorCode, colorName string) (int64, error) {
	colorCode = normalizeBlackColorCode(colorCode, colorName)
	tx, err := DB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	result, err := tx.Exec(`
		INSERT INTO products (name, spec, unit, packaging, stock, avg_cost, price, product_series_id, color_code, color_name)
		VALUES (?, ?, ?, ?, 0, 0, ?, ?, ?, ?)
	`, name, spec, unit, packaging, price, productSeriesID, colorCode, colorName)
	if err != nil {
		return 0, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := ensureBarePackagingOptionForProduct(tx, int(id)); err != nil {
		return 0, err
	}
	if stock > 0 {
		if _, err := ApplyStockDeltaTx(tx, StockMovementInput{
			ItemType:      InventoryItemProduct,
			ItemID:        int(id),
			Quantity:      float64(stock),
			UnitCost:      0,
			MovementType:  MovementOpening,
			ReferenceType: "product_create",
			ReferenceID:   id,
			Remark:        "新建产品期初库存",
		}); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

// UpdateProduct 保留旧调用入口。
func UpdateProduct(id int, name, spec, unit, packaging string, _ int, price float64) error {
	return UpdateProductWithConfig(id, name, spec, unit, packaging, price, 0, "", "")
}

func UpdateProductWithConfig(id int, name, spec, unit, packaging string, price float64, productSeriesID int, colorCode, colorName string) error {
	colorCode = normalizeBlackColorCode(colorCode, colorName)
	_, err := DB.Exec(`
		UPDATE products
		SET name = ?, spec = ?, unit = ?, packaging = ?, price = ?,
		    product_series_id = ?, color_code = ?, color_name = ?
		WHERE id = ?
	`, name, spec, unit, packaging, price, productSeriesID, colorCode, colorName, id)
	return err
}

func UpdateProductStock(_ int, _ int) error {
	return fmt.Errorf("库存不能通过编辑资料修改，请使用生产入库、出库或库存盘点")
}

func DeleteProduct(id int) error {
	_, err := DB.Exec("DELETE FROM products WHERE id = ?", id)
	return err
}
