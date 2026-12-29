package models

// EnsureCoreBusinessTables 确保最基础的业务表存在。
// 旧版本启动逻辑默认 products、raw_materials、orders、order_items 已经由 SQL 脚本创建，
// 只对已有表补字段；当数据库为空、恢复不完整或只导入了部分表时，会在第一次 ALTER 时直接失败。
// 这里使用 CREATE TABLE IF NOT EXISTS，只补缺失结构，不删除、不覆盖任何已有表和数据。
func EnsureCoreBusinessTables() error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS products (
			id INT AUTO_INCREMENT PRIMARY KEY COMMENT '产品ID',
			name VARCHAR(100) NOT NULL COMMENT '产品名称',
			spec VARCHAR(100) NOT NULL DEFAULT '' COMMENT '规格型号',
			unit VARCHAR(20) NOT NULL DEFAULT '个' COMMENT '单位',
			packaging VARCHAR(50) NOT NULL DEFAULT '' COMMENT '包装说明',
			stock INT NOT NULL DEFAULT 0 COMMENT '实际库存',
			avg_cost DECIMAL(14,4) NOT NULL DEFAULT 0 COMMENT '移动加权平均成本',
			price DECIMAL(10,2) NOT NULL DEFAULT 0 COMMENT '销售单价',
			product_series_id INT NOT NULL DEFAULT 0 COMMENT '产品系列ID',
			color_code VARCHAR(30) NOT NULL DEFAULT '' COMMENT '颜色代码',
			color_name VARCHAR(50) NOT NULL DEFAULT '' COMMENT '颜色名称',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
			KEY idx_products_series (product_series_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='产品档案'`,

		`CREATE TABLE IF NOT EXISTS raw_materials (
			id INT AUTO_INCREMENT PRIMARY KEY COMMENT '原材料ID',
			name VARCHAR(100) NOT NULL COMMENT '原材料名称',
			spec VARCHAR(100) NOT NULL DEFAULT '' COMMENT '规格型号',
			material_category VARCHAR(30) NOT NULL DEFAULT 'other' COMMENT '物料分类',
			color_code VARCHAR(30) NOT NULL DEFAULT '' COMMENT '颜色代码',
			color_name VARCHAR(50) NOT NULL DEFAULT '' COMMENT '颜色名称',
			color_slot INT NOT NULL DEFAULT 0 COMMENT '颜色槽位',
			stock DECIMAL(14,3) NOT NULL DEFAULT 0 COMMENT '实际库存',
			unit VARCHAR(20) NOT NULL DEFAULT '个' COMMENT '单位',
			min_stock DECIMAL(14,3) NOT NULL DEFAULT 0 COMMENT '安全库存',
			price DECIMAL(10,2) NOT NULL DEFAULT 0 COMMENT '参考单价',
			avg_cost DECIMAL(14,4) NOT NULL DEFAULT 0 COMMENT '移动加权平均成本',
			images TEXT NULL COMMENT '图片路径JSON',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
			KEY idx_raw_materials_category (material_category)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='原材料档案'`,

		`CREATE TABLE IF NOT EXISTS product_bom (
			id INT AUTO_INCREMENT PRIMARY KEY COMMENT 'BOM记录ID',
			product_id INT NOT NULL COMMENT '产品ID',
			raw_material_id INT NOT NULL COMMENT '原材料ID',
			quantity DECIMAL(14,6) NOT NULL DEFAULT 0 COMMENT '单件用量',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
			KEY idx_product_bom_product_id (product_id),
			KEY idx_product_bom_raw_material_id (raw_material_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='产品专属BOM'`,

		`CREATE TABLE IF NOT EXISTS orders (
			id INT AUTO_INCREMENT PRIMARY KEY COMMENT '订单ID',
			order_no VARCHAR(32) NOT NULL COMMENT '订单号',
			customer_name VARCHAR(100) NOT NULL COMMENT '客户名称',
			customer_id INT NOT NULL DEFAULT 0 COMMENT '关联客户ID',
			owner_user_id INT NOT NULL DEFAULT 0 COMMENT '负责人/业务员用户ID',
			customer_address VARCHAR(255) NOT NULL DEFAULT '' COMMENT '客户地址',
			customer_phone VARCHAR(50) NOT NULL DEFAULT '' COMMENT '客户电话',
			region VARCHAR(100) NOT NULL DEFAULT '' COMMENT '地区',
			order_date DATE NULL COMMENT '下单日期',
			expected_shipping_date DATE NULL COMMENT '预计发货日期',
			customer_required_date DATE NULL COMMENT '客户需求到货日',
			logistics_days INT NOT NULL DEFAULT 0 COMMENT '物流天数',
			delivery_date DATE NULL COMMENT '旧版交付日期',
			shipped_date DATE NULL COMMENT '实际发货日期',
			total_amount DECIMAL(14,2) NOT NULL DEFAULT 0 COMMENT '订单总金额',
			status TINYINT NOT NULL DEFAULT 0 COMMENT '订单状态',
			payment_status TINYINT NOT NULL DEFAULT 0 COMMENT '回款状态',
			prepared_by VARCHAR(100) NOT NULL DEFAULT '' COMMENT '制单人',
			payment_settlement VARCHAR(50) NOT NULL DEFAULT '现付' COMMENT '货款结算',
			freight_payment VARCHAR(50) NOT NULL DEFAULT '现付' COMMENT '运费支付',
			freight_recovery VARCHAR(20) NOT NULL DEFAULT '可回收' COMMENT '运费回收',
			transport_method VARCHAR(50) NOT NULL DEFAULT '物流' COMMENT '运输方式',
			currency VARCHAR(20) NOT NULL DEFAULT 'CNY' COMMENT '币种',
			trade_terms VARCHAR(20) NOT NULL DEFAULT '' COMMENT '贸易术语',
			shipping_mark VARCHAR(1000) NOT NULL DEFAULT '' COMMENT '唛头',
			remark TEXT NULL COMMENT '备注',
			created_by_user_id INT NULL COMMENT '创建人用户ID',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
			UNIQUE KEY uniq_orders_order_no (order_no),
			KEY idx_orders_status (status),
			KEY idx_orders_customer_id (customer_id),
			KEY idx_orders_created_at (created_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='订单主表'`,

		`CREATE TABLE IF NOT EXISTS order_items (
			id INT AUTO_INCREMENT PRIMARY KEY COMMENT '明细ID',
			order_id INT NOT NULL COMMENT '订单ID',
			product_id INT NOT NULL COMMENT '产品ID',
			quantity INT NOT NULL COMMENT '销售数量',
			price DECIMAL(10,2) NOT NULL DEFAULT 0 COMMENT '下单单价',
			ink_series_id INT NOT NULL DEFAULT 0 COMMENT '订单实际墨水系列ID',
			bom_customized TINYINT NOT NULL DEFAULT 0 COMMENT '是否客户定制BOM',
			bom_note VARCHAR(255) NOT NULL DEFAULT '' COMMENT '订单BOM备注',
			packaging_option_id INT NOT NULL DEFAULT 0 COMMENT '订单包装方案ID',
			packaging_option_name VARCHAR(100) NOT NULL DEFAULT '' COMMENT '订单包装方案名称快照',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
			KEY idx_order_items_order_id (order_id),
			KEY idx_order_items_product_id (product_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='订单明细表'`,
	}
	for _, statement := range statements {
		if _, err := DB.Exec(statement); err != nil {
			return err
		}
	}
	return nil
}
