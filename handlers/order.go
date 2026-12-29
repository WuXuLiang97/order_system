package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"order-system/models"
	"order-system/utils"
	"strconv"
	"strings"
	"time"
)

type OrderCreateRequest struct {
	ID                   int               `json:"id"`
	SaveAsDraft          bool              `json:"save_as_draft"`
	CustomerName         string            `json:"customer_name"`
	CustomerID           int               `json:"customer_id"`
	CustomerAction       string            `json:"customer_action"`
	OwnerUserID          int               `json:"owner_user_id"`
	Region               string            `json:"region"`
	CustomerAddress      string            `json:"customer_address"`
	CustomerPhone        string            `json:"customer_phone"`
	Currency             string            `json:"currency"`
	TradeTerms           string            `json:"trade_terms"`
	ShippingMark         string            `json:"shipping_mark"`
	OrderDate            string            `json:"order_date"`
	ExpectedShippingDate string            `json:"expected_shipping_date"`
	CustomerRequiredDate string            `json:"customer_required_date"`
	LogisticsDays        int               `json:"logistics_days"`
	PaymentStatus        int               `json:"payment_status"`
	PreparedBy           string            `json:"prepared_by"`
	PaymentSettlement    string            `json:"payment_settlement"`
	FreightPayment       string            `json:"freight_payment"`
	FreightRecovery      string            `json:"freight_recovery"`
	TransportMethod      string            `json:"transport_method"`
	Remark               string            `json:"remark"`
	Items                []OrderCreateItem `json:"items"`
}

const (
	orderCustomerActionLink   = "link"
	orderCustomerActionCreate = "create"
	orderCustomerActionNone   = "none"
)

type orderCustomerQueryer interface {
	QueryRow(query string, args ...any) *sql.Row
}

// normalizeOrderCustomerAction 统一校验“关联已有客户 / 新建客户档案 / 仅提交订单”三种提交语义。
func normalizeOrderCustomerAction(raw string, customerID int, saveAsDraft, canManage bool) (string, int, string) {
	action := strings.ToLower(strings.TrimSpace(raw))
	if action == "" {
		if customerID > 0 {
			action = orderCustomerActionLink
		} else {
			action = orderCustomerActionNone
		}
	}
	switch action {
	case orderCustomerActionLink:
		if customerID <= 0 {
			return "", http.StatusBadRequest, "关联已有客户时必须选择客户档案"
		}
	case orderCustomerActionCreate:
		if customerID > 0 {
			return "", http.StatusBadRequest, "关联已有客户与新建客户档案不能同时选择"
		}
		if saveAsDraft {
			return "", http.StatusBadRequest, "保存草稿时不能同时创建客户档案"
		}
		if !canManage {
			return "", http.StatusForbidden, "当前账号没有新建客户档案权限"
		}
	case orderCustomerActionNone:
		if customerID > 0 {
			return "", http.StatusBadRequest, "仅提交订单时不能同时关联客户档案"
		}
	default:
		return "", http.StatusBadRequest, "客户档案操作方式不正确"
	}
	return action, 0, ""
}

func verifyOrderCustomerExists(q orderCustomerQueryer, customerID int) error {
	if customerID <= 0 {
		return nil
	}
	var id int
	if err := q.QueryRow("SELECT id FROM customers WHERE id = ?", customerID).Scan(&id); err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("关联的客户档案不存在")
		}
		return err
	}
	return nil
}

func customerCurrencyFromOrder(value string) string {
	value = strings.ToUpper(strings.TrimSpace(value))
	if containsStr(models.Currencies, value) {
		return value
	}
	return defaultCurrency
}

func customerTradeTermsFromOrder(value string) string {
	value = strings.ToUpper(strings.TrimSpace(value))
	if containsStr(models.TradeTerms, value) {
		return value
	}
	return ""
}

// customerPaymentTermsFromOrderSettlement 将订单结算方式反向映射为客户档案可维护的账期选项。
func customerPaymentTermsFromOrderSettlement(settlement string) string {
	settlement = strings.TrimSpace(settlement)
	switch settlement {
	case "", "现付":
		return "现结"
	}
	if containsStr(models.PaymentTerms, settlement) {
		return settlement
	}
	return "其他"
}

type OrderCreateItem struct {
	ProductID         int                   `json:"product_id"`
	Quantity          int                   `json:"quantity"`
	Price             *float64              `json:"price"`
	InkSeriesID       int                   `json:"ink_series_id"`
	PackagingOptionID int                   `json:"packaging_option_id"`
	BOMCustomized     bool                  `json:"bom_customized"`
	BOMNote           string                `json:"bom_note"`
	BOM               []models.BOMInputItem `json:"bom"`
}

type orderItemView struct {
	OrderItemID         int                             `json:"order_item_id"`
	ProductID           int                             `json:"product_id"`
	ProductName         string                          `json:"product_name"`
	Spec                string                          `json:"spec"`
	Unit                string                          `json:"unit"`
	Quantity            int                             `json:"quantity"`
	Price               float64                         `json:"price"`
	InkSeriesID         int                             `json:"ink_series_id"`
	InkSeriesCode       string                          `json:"ink_series_code"`
	InkSeriesName       string                          `json:"ink_series_name"`
	BOMCustomized       bool                            `json:"bom_customized"`
	BOMNote             string                          `json:"bom_note"`
	BOM                 []models.OrderItemBOMLine       `json:"bom"`
	ShippedQuantity     float64                         `json:"shipped_quantity"`
	RemainingQuantity   float64                         `json:"remaining_quantity"`
	PackagingOptionID   int                             `json:"packaging_option_id"`
	PackagingOptionName string                          `json:"packaging_option_name"`
	PackagingBOM        []models.OrderItemPackagingLine `json:"packaging_bom"`
}

type orderListRow struct {
	models.Order
	Items []orderItemView `json:"items"`
}

// orderStockItem 需要调整库存的订单明细行（产品与数量）。
type orderStockItem struct {
	ProductID int
	Quantity  int
}

// orderStatusDraft 表示订单尚未正式提交，不占用库存，也不会进入生产/采购需求。
const orderStatusDraft = 5

type preparedOrderItem struct {
	ProductID           int
	Quantity            int
	Price               float64
	InkSeriesID         int
	BOMCustomized       bool
	BOMNote             string
	BOM                 []models.BOMLine
	PackagingOptionID   int
	PackagingOptionName string
	PackagingBOM        []models.PackagingBOMItem
}

type orderMainValues struct {
	OrderNo              string
	CustomerName         string
	CustomerID           int
	OwnerUserID          int
	Region               string
	CustomerAddress      string
	CustomerPhone        string
	OrderDate            interface{}
	ExpectedShippingDate interface{}
	CustomerRequiredDate interface{}
	LogisticsDays        int
	TotalAmount          float64
	PaymentStatus        int
	PreparedBy           string
	PaymentSettlement    string
	FreightPayment       string
	FreightRecovery      string
	TransportMethod      string
	Currency             string
	TradeTerms           string
	ShippingMark         string
	Remark               string
}

// CreateOrder 创建订单或保存/提交草稿。草稿不占用库存，正式提交时才生成订单号并建立占用。
func CreateOrder(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req OrderCreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	tx, err := models.DB.Begin()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	existingDraft := false
	currentOrderNo := ""
	if req.ID > 0 {
		var currentStatus int
		var orderCreatedBy sql.NullInt64
		var orderOwner sql.NullInt64
		err = tx.QueryRow(`
            SELECT order_no, status, created_by_user_id, owner_user_id
            FROM orders
            WHERE id = ?
            FOR UPDATE
        `, req.ID).Scan(&currentOrderNo, &currentStatus, &orderCreatedBy, &orderOwner)
		if err == sql.ErrNoRows {
			http.Error(w, "Order not found", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if currentStatus != orderStatusDraft {
			writeJSONError(w, http.StatusBadRequest, "仅草稿订单可以通过创建页继续提交")
			return
		}
		if !canEditOrder(CurrentUser(r), nullIntPtr(orderCreatedBy), nullIntPtr(orderOwner)) {
			writeJSONError(w, http.StatusForbidden, "没有权限修改该草稿")
			return
		}
		existingDraft = true
	}

	customerName := strings.TrimSpace(req.CustomerName)
	if !req.SaveAsDraft {
		if customerName == "" {
			http.Error(w, "Customer name is required", http.StatusBadRequest)
			return
		}
		if len(req.Items) == 0 {
			http.Error(w, "At least one product is required", http.StatusBadRequest)
			return
		}
	}

	customerID := req.CustomerID
	if customerID < 0 {
		customerID = 0
	}
	user := CurrentUser(r)
	customerAction, actionStatus, actionError := normalizeOrderCustomerAction(req.CustomerAction, customerID, req.SaveAsDraft, HasPermission(user, PermCustomerManage))
	if actionError != "" {
		writeJSONError(w, actionStatus, actionError)
		return
	}
	if err := verifyOrderCustomerExists(tx, customerID); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	orderDateRaw, err := parsePurchaseDate(req.OrderDate)
	if err != nil {
		http.Error(w, "下单日期格式不正确", http.StatusBadRequest)
		return
	}
	orderDate := time.Now()
	if t, ok := orderDateRaw.(time.Time); ok {
		orderDate = t
	}
	expectedShippingDate, err := parsePurchaseDate(req.ExpectedShippingDate)
	if err != nil {
		http.Error(w, "预计发货日期格式不正确", http.StatusBadRequest)
		return
	}
	customerRequiredDate, err := parsePurchaseDate(req.CustomerRequiredDate)
	if err != nil {
		http.Error(w, "客户需求到货日格式不正确", http.StatusBadRequest)
		return
	}
	logisticsDays := req.LogisticsDays
	if logisticsDays < 0 {
		logisticsDays = 0
	}

	canManageFullBOM := canManageFullBOMPermission(r)
	items := make([]preparedOrderItem, 0, len(req.Items))
	var total float64
	for _, item := range req.Items {
		if req.SaveAsDraft {
			if item.ProductID <= 0 {
				continue
			}
		} else if item.ProductID <= 0 {
			http.Error(w, "请选择产品", http.StatusBadRequest)
			return
		}

		quantity := item.Quantity
		if req.SaveAsDraft && quantity < 0 {
			quantity = 0
		}
		if !req.SaveAsDraft && quantity <= 0 {
			http.Error(w, "产品数量必须大于0", http.StatusBadRequest)
			return
		}

		var productPrice float64
		var seriesStatus int
		err := tx.QueryRow(`SELECT p.price, COALESCE(ps.status, 1)
			FROM products p LEFT JOIN product_series ps ON ps.id = p.product_series_id
			WHERE p.id = ?`, item.ProductID).Scan(&productPrice, &seriesStatus)
		if err != nil {
			if err == sql.ErrNoRows {
				http.Error(w, fmt.Sprintf("Product ID %d not found", item.ProductID), http.StatusBadRequest)
			} else {
				http.Error(w, err.Error(), http.StatusInternalServerError)
			}
			return
		}
		if seriesStatus == 0 {
			http.Error(w, "产品系列已停用，不能用于新订单", http.StatusBadRequest)
			return
		}

		price := productPrice
		if item.Price != nil {
			price = *item.Price
		}
		if req.SaveAsDraft && price < 0 {
			price = 0
		}
		if !req.SaveAsDraft && price < 0 {
			http.Error(w, "产品单价不能小于0", http.StatusBadRequest)
			return
		}

		bomCustomized := item.BOMCustomized || len(item.BOM) > 0
		bomLines := []models.BOMLine{}
		resolvedInkSeriesID := item.InkSeriesID
		if bomCustomized {
			if len(item.BOM) == 0 {
				http.Error(w, "客户定制 BOM 至少需要一行原材料", http.StatusBadRequest)
				return
			}
			bomLines, err = models.NormalizeCustomBOMTx(tx, item.ProductID, item.InkSeriesID, item.BOM)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if !canManageFullBOM {
				defaultLines, _, resolveErr := models.ResolveProductBOMTx(tx, item.ProductID, item.InkSeriesID)
				if resolveErr != nil {
					http.Error(w, resolveErr.Error(), http.StatusBadRequest)
					return
				}
				if err := models.ValidateInkOnlyCustomBOM(defaultLines, bomLines); err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
			}
		} else {
			bomLines, resolvedInkSeriesID, err = models.ResolveProductBOMTx(tx, item.ProductID, item.InkSeriesID)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
		}

		packagingOption, packagingItems, err := models.ResolveOrderItemPackagingTx(tx, item.ProductID, item.PackagingOptionID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		packagingOptionID := 0
		packagingOptionName := ""
		if packagingOption != nil {
			packagingOptionID = packagingOption.ID
			packagingOptionName = packagingOption.Name
		}
		baseMaterialIDs := make(map[int]bool, len(bomLines))
		for _, line := range bomLines {
			baseMaterialIDs[line.RawMaterialID] = true
		}
		for _, item := range packagingItems {
			if baseMaterialIDs[item.RawMaterialID] {
				http.Error(w, fmt.Sprintf("包装材料「%s」已同时存在于生产 BOM，不能重复扣料，请先调整生产 BOM 或包装方案", item.RawMaterialName), http.StatusBadRequest)
				return
			}
		}

		items = append(items, preparedOrderItem{
			ProductID: item.ProductID, Quantity: quantity, Price: price,
			InkSeriesID: resolvedInkSeriesID, BOMCustomized: bomCustomized,
			BOMNote: strings.TrimSpace(item.BOMNote), BOM: bomLines,
			PackagingOptionID: packagingOptionID, PackagingOptionName: packagingOptionName,
			PackagingBOM: packagingItems,
		})
		total += price * float64(quantity)
	}

	if !req.SaveAsDraft && len(items) == 0 {
		http.Error(w, "At least one product is required", http.StatusBadRequest)
		return
	}

	preparedBy := strings.TrimSpace(req.PreparedBy)
	if preparedBy == "" {
		if user != nil {
			preparedBy = user.DisplayName
			if preparedBy == "" {
				preparedBy = user.Username
			}
		}
	}
	ownerUserID := req.OwnerUserID
	if ownerUserID < 0 {
		ownerUserID = 0
	}
	if ownerUserID == 0 && user != nil {
		ownerUserID = user.ID
	}

	customerCreated := false
	createdCustomerCode := ""
	if customerAction == orderCustomerActionCreate {
		if user == nil {
			writeJSONError(w, http.StatusUnauthorized, "请先登录后再创建客户档案")
			return
		}
		orderSettlement := orderOptionDefault(req.PaymentSettlement, "现付")
		profileReq := customerReq{
			Name:          customerName,
			Phone:         strings.TrimSpace(req.CustomerPhone),
			Address:       strings.TrimSpace(req.CustomerAddress),
			Currency:      customerCurrencyFromOrder(req.Currency),
			PaymentTerms:  customerPaymentTermsFromOrderSettlement(orderSettlement),
			TradeTerms:    customerTradeTermsFromOrder(req.TradeTerms),
			CountryRegion: strings.TrimSpace(req.Region),
			ShippingMark:  strings.TrimSpace(req.ShippingMark),
			OwnerUserID:   user.ID,
		}
		normalizeCustomerReq(&profileReq)
		if err := validateCustomerReq(&profileReq); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		newCustomerID, newCustomerCode, err := models.AddCustomerTx(tx, customerFromReq(&profileReq), user.ID)
		if err != nil {
			log.Printf("创建订单时创建客户档案失败: %v", err)
			writeJSONError(w, http.StatusInternalServerError, "创建客户档案失败，订单未提交，请重试")
			return
		}
		customerID = int(newCustomerID)
		createdCustomerCode = newCustomerCode
		customerCreated = true
	}

	values := orderMainValues{
		OrderNo:              currentOrderNo,
		CustomerName:         customerName,
		CustomerID:           customerID,
		OwnerUserID:          ownerUserID,
		Region:               strings.TrimSpace(req.Region),
		CustomerAddress:      strings.TrimSpace(req.CustomerAddress),
		CustomerPhone:        strings.TrimSpace(req.CustomerPhone),
		OrderDate:            orderDate,
		ExpectedShippingDate: expectedShippingDate,
		CustomerRequiredDate: customerRequiredDate,
		LogisticsDays:        logisticsDays,
		TotalAmount:          total,
		PaymentStatus:        req.PaymentStatus,
		PreparedBy:           preparedBy,
		PaymentSettlement:    orderOptionDefault(req.PaymentSettlement, "现付"),
		FreightPayment:       orderOptionDefault(req.FreightPayment, "现付"),
		FreightRecovery:      orderOptionDefault(req.FreightRecovery, "可回收"),
		TransportMethod:      orderOptionDefault(req.TransportMethod, "物流"),
		Currency:             orderOptionDefault(req.Currency, "CNY"),
		TradeTerms:           strings.TrimSpace(req.TradeTerms),
		ShippingMark:         strings.TrimSpace(req.ShippingMark),
		Remark:               req.Remark,
	}

	reservedTotal := 0.0
	unreservedTotal := 0.0
	orderID := req.ID
	message := "草稿保存成功"

	if req.SaveAsDraft {
		values.OrderNo = currentOrderNo
		if orderID == 0 {
			localID := 0
			if user := CurrentUser(r); user != nil {
				localID = user.ID
			}
			values.OrderNo = newDraftOrderNo(localID)
			var createdBy interface{} = nil
			if user := CurrentUser(r); user != nil {
				createdBy = user.ID
			}
			orderID64, err := insertOrderMainTx(tx, values, orderStatusDraft, createdBy)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			orderID = int(orderID64)
		} else {
			if err := updateOrderMainTx(tx, orderID, values, orderStatusDraft); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		}
		if err := replaceOrderItemsTx(tx, orderID, items, requestUserID(r)); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	} else {
		orderNo, err := models.NextOrderNoTx(tx, orderDate)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		values.OrderNo = orderNo
		if existingDraft {
			if err := updateOrderMainTx(tx, orderID, values, 0); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			message = "订单提交成功"
		} else {
			var createdBy interface{} = nil
			if user := CurrentUser(r); user != nil {
				createdBy = user.ID
			}
			orderID64, err := insertOrderMainTx(tx, values, 0, createdBy)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			orderID = int(orderID64)
			message = "订单创建成功"
		}
		reservedTotal, unreservedTotal, err = replaceOrderItemsAndReserveTx(tx, orderID, items, requestUserID(r))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}

	if err := tx.Commit(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	responseStatus := http.StatusCreated
	if existingDraft {
		responseStatus = http.StatusOK
	}
	savedStatus := 0
	if req.SaveAsDraft {
		savedStatus = orderStatusDraft
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(responseStatus)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"id":                  orderID,
		"order_no":            values.OrderNo,
		"status":              savedStatus,
		"total":               total,
		"message":             message,
		"reserved_quantity":   reservedTotal,
		"unreserved_quantity": unreservedTotal,
		"customer_id":         customerID,
		"customer_created":    customerCreated,
		"customer_code":       createdCustomerCode,
	})
}

func newDraftOrderNo(userID int) string {
	return fmt.Sprintf("DRAFT-%x-%x", userID, time.Now().UnixNano())
}

func insertOrderMainTx(tx *sql.Tx, values orderMainValues, status int, createdBy interface{}) (int64, error) {
	result, err := tx.Exec(`
        INSERT INTO orders
        (order_no, customer_name, region, customer_address, customer_phone,
         order_date, expected_shipping_date, customer_required_date, logistics_days, delivery_date, total_amount, status, payment_status,
         prepared_by, created_by_user_id, payment_settlement, freight_payment, freight_recovery, transport_method, remark,
         customer_id, owner_user_id, currency, trade_terms, shipping_mark)
        VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, NULL, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
    `, values.OrderNo, values.CustomerName, values.Region, values.CustomerAddress, values.CustomerPhone,
		values.OrderDate, values.ExpectedShippingDate, values.CustomerRequiredDate, values.LogisticsDays, values.TotalAmount, status, values.PaymentStatus,
		values.PreparedBy, createdBy, values.PaymentSettlement, values.FreightPayment, values.FreightRecovery, values.TransportMethod, values.Remark,
		values.CustomerID, values.OwnerUserID, values.Currency, values.TradeTerms, values.ShippingMark)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

func updateOrderMainTx(tx *sql.Tx, orderID int, values orderMainValues, status int) error {
	_, err := tx.Exec(`
        UPDATE orders SET
            order_no = ?,
            customer_name = ?,
            region = ?,
            customer_address = ?,
            customer_phone = ?,
            order_date = ?,
            expected_shipping_date = ?,
            customer_required_date = ?,
            logistics_days = ?,
            total_amount = ?,
            status = ?,
            payment_status = ?,
            prepared_by = ?,
            payment_settlement = ?,
            freight_payment = ?,
            freight_recovery = ?,
            transport_method = ?,
            remark = ?,
            customer_id = ?,
            owner_user_id = ?,
            currency = ?,
            trade_terms = ?,
            shipping_mark = ?
        WHERE id = ?
    `, values.OrderNo, values.CustomerName, values.Region, values.CustomerAddress, values.CustomerPhone,
		values.OrderDate, values.ExpectedShippingDate, values.CustomerRequiredDate, values.LogisticsDays, values.TotalAmount, status,
		values.PaymentStatus, values.PreparedBy, values.PaymentSettlement, values.FreightPayment, values.FreightRecovery,
		values.TransportMethod, values.Remark, values.CustomerID, values.OwnerUserID, values.Currency, values.TradeTerms,
		values.ShippingMark, orderID)
	return err
}

func replaceOrderItemsTx(tx *sql.Tx, orderID int, items []preparedOrderItem, userID int) error {
	if _, err := tx.Exec("DELETE FROM order_item_packaging_snapshot WHERE order_id = ?", orderID); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM order_item_bom_snapshot WHERE order_id = ?", orderID); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM order_items WHERE order_id = ?", orderID); err != nil {
		return err
	}
	for _, item := range items {
		result, err := tx.Exec(`INSERT INTO order_items
			(order_id, product_id, quantity, price, ink_series_id, bom_customized, bom_note,
			 packaging_option_id, packaging_option_name)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			orderID, item.ProductID, item.Quantity, item.Price, item.InkSeriesID, boolToInt(item.BOMCustomized), item.BOMNote,
			item.PackagingOptionID, item.PackagingOptionName)
		if err != nil {
			return err
		}
		orderItemID, err := result.LastInsertId()
		if err != nil {
			return err
		}
		sourceType := models.BOMSourceResolved
		if item.BOMCustomized {
			sourceType = models.BOMSourceCustom
		}
		if err := models.InsertOrderItemBOMSnapshotTx(tx, orderID, int(orderItemID), item.ProductID, item.InkSeriesID, float64(item.Quantity), item.BOM, sourceType); err != nil {
			return err
		}
		if err := models.InsertOrderItemPackagingSnapshotTx(tx, orderID, int(orderItemID), item.ProductID,
			item.PackagingOptionID, item.PackagingOptionName, float64(item.Quantity), item.PackagingBOM); err != nil {
			return err
		}
		if err := models.CaptureOrderItemBOMVersionTx(tx, orderID, int(orderItemID), "订单初始 BOM", userID, item.BOM); err != nil {
			return err
		}
	}
	return nil
}

func replaceOrderItemsAndReserveTx(tx *sql.Tx, orderID int, items []preparedOrderItem, userID int) (float64, float64, error) {
	if _, err := tx.Exec("DELETE FROM order_item_packaging_snapshot WHERE order_id = ?", orderID); err != nil {
		return 0, 0, err
	}
	if _, err := tx.Exec("DELETE FROM order_item_bom_snapshot WHERE order_id = ?", orderID); err != nil {
		return 0, 0, err
	}
	if _, err := tx.Exec("DELETE FROM order_items WHERE order_id = ?", orderID); err != nil {
		return 0, 0, err
	}
	if _, err := tx.Exec("DELETE FROM order_bom_snapshot WHERE order_id = ?", orderID); err != nil {
		return 0, 0, err
	}

	reservedTotal := 0.0
	unreservedTotal := 0.0
	for _, item := range items {
		result, err := tx.Exec(`INSERT INTO order_items
			(order_id, product_id, quantity, price, ink_series_id, bom_customized, bom_note,
			 packaging_option_id, packaging_option_name)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			orderID, item.ProductID, item.Quantity, item.Price, item.InkSeriesID, boolToInt(item.BOMCustomized), item.BOMNote,
			item.PackagingOptionID, item.PackagingOptionName)
		if err != nil {
			return 0, 0, err
		}
		orderItemID, err := result.LastInsertId()
		if err != nil {
			return 0, 0, err
		}

		reserved, _, err := models.ReserveProductForOrderTx(tx, orderID, int(orderItemID), item.ProductID, float64(item.Quantity))
		if err != nil {
			return 0, 0, fmt.Errorf("Product ID %d reservation failed: %w", item.ProductID, err)
		}
		reservedTotal += reserved
		unreservedTotal += float64(item.Quantity) - reserved

		sourceType := models.BOMSourceResolved
		if item.BOMCustomized {
			sourceType = models.BOMSourceCustom
		}
		if err := models.InsertOrderItemBOMSnapshotTx(tx, orderID, int(orderItemID), item.ProductID, item.InkSeriesID, float64(item.Quantity), item.BOM, sourceType); err != nil {
			return 0, 0, err
		}
		if err := models.InsertOrderItemPackagingSnapshotTx(tx, orderID, int(orderItemID), item.ProductID,
			item.PackagingOptionID, item.PackagingOptionName, float64(item.Quantity), item.PackagingBOM); err != nil {
			return 0, 0, err
		}
		if err := models.CaptureOrderItemBOMVersionTx(tx, orderID, int(orderItemID), "订单初始 BOM", userID, item.BOM); err != nil {
			return 0, 0, err
		}
	}
	return reservedTotal, unreservedTotal, nil
}
func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

// GetOrders 获取订单列表（支持状态筛选和搜索，返回订单及明细）
func GetOrders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	statusStr := r.URL.Query().Get("status")
	keyword := r.URL.Query().Get("keyword")
	user := CurrentUser(r)
	perms := PermissionsFor(user)
	viewAll := perms[PermOrderViewAll] || perms[PermOrderEditAll]

	query := `
        SELECT id, order_no, customer_name, region, customer_address, customer_phone,
               order_date, expected_shipping_date, customer_required_date, logistics_days, delivery_date, total_amount, status, payment_status,
               prepared_by, created_by_user_id, owner_user_id, payment_settlement, freight_payment, freight_recovery, transport_method,
               customer_id, currency, trade_terms, shipping_mark,
               created_at, COALESCE(remark, '') AS remark, COALESCE((SELECT COALESCE(NULLIF(u2.display_name, ''), u2.username, '') FROM users u2 WHERE u2.id = orders.owner_user_id), '') AS owner_name,
               COALESCE((SELECT c.code FROM customers c WHERE c.id = orders.customer_id), '') AS customer_code,
               COALESCE((SELECT c.full_name FROM customers c WHERE c.id = orders.customer_id), '') AS customer_full_name
        FROM orders
        WHERE 1=1
    `
	var args []interface{}

	if statusStr != "" {
		status, err := strconv.Atoi(statusStr)
		if err == nil && status >= 0 && status <= orderStatusDraft {
			query += " AND status = ?"
			args = append(args, status)
		}
	}

	var searchIDs []int
	if keyword != "" {
		results, err := models.SearchEntity("order", keyword, 500)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		for _, item := range results {
			searchIDs = append(searchIDs, item.ID)
		}
		if len(searchIDs) == 0 {
			query += " AND 1=0"
		} else {
			placeholders := make([]string, len(searchIDs))
			for i, id := range searchIDs {
				placeholders[i] = "?"
				args = append(args, id)
			}
			query += " AND id IN (" + strings.Join(placeholders, ",") + ")"
		}
	}

	if !viewAll {
		if user != nil {
			query += " AND (created_by_user_id = ? OR owner_user_id = ?)"
			args = append(args, user.ID, user.ID)
		} else {
			query += " AND 1=0"
		}
	}

	if len(searchIDs) > 0 {
		placeholders := make([]string, len(searchIDs))
		for i, id := range searchIDs {
			placeholders[i] = "?"
			args = append(args, id)
		}
		query += " ORDER BY FIELD(id, " + strings.Join(placeholders, ",") + ")"
	} else {
		query += " ORDER BY id DESC"
	}

	rows, err := models.DB.Query(query, args...)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var result []orderListRow
	for rows.Next() {
		var o models.Order
		var orderDate sql.NullTime
		var expectedDate sql.NullTime
		var deliveryDate sql.NullTime
		var requiredDate sql.NullTime
		var logisticsDays int
		var createdByUser sql.NullInt64
		err := rows.Scan(&o.ID, &o.OrderNo, &o.CustomerName, &o.Region, &o.CustomerAddress, &o.CustomerPhone,
			&orderDate, &expectedDate, &requiredDate, &logisticsDays, &deliveryDate, &o.TotalAmount, &o.Status, &o.PaymentStatus,
			&o.PreparedBy, &createdByUser, &o.OwnerUserID, &o.PaymentSettlement, &o.FreightPayment, &o.FreightRecovery, &o.TransportMethod,
			&o.CustomerID, &o.Currency, &o.TradeTerms, &o.ShippingMark, &o.CreatedAt, &o.Remark, &o.OwnerName, &o.CustomerCode, &o.CustomerFullName)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if orderDate.Valid {
			o.OrderDate = &orderDate.Time
		}
		if expectedDate.Valid {
			o.ExpectedShippingDate = &expectedDate.Time
		}
		if requiredDate.Valid {
			o.CustomerRequiredDate = &requiredDate.Time
		}
		o.LogisticsDays = logisticsDays
		if createdByUser.Valid {
			uid := int(createdByUser.Int64)
			o.CreatedByUserID = &uid
		}
		computeOrderWarning(&o, time.Now())
		if deliveryDate.Valid {
			o.DeliveryDate = &deliveryDate.Time
		}

		items, err := getOrderItems(o.ID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		result = append(result, orderListRow{Order: o, Items: items})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

func getOrderItems(orderID int) ([]orderItemView, error) {
	rows, err := models.DB.Query(`
        SELECT oi.id, oi.product_id, oi.quantity, oi.price, p.name AS product_name,
               COALESCE(p.spec, '') AS spec, COALESCE(p.unit, '') AS unit,
               oi.ink_series_id, COALESCE(ins.code, '') AS ink_series_code,
               COALESCE(ins.name, '') AS ink_series_name, oi.bom_customized,
               COALESCE(oi.bom_note, '') AS bom_note,
               oi.packaging_option_id, COALESCE(oi.packaging_option_name, '') AS packaging_option_name,
               COALESCE(SUM(poi.quantity), 0) AS shipped_quantity
        FROM order_items oi
        JOIN products p ON oi.product_id = p.id
        LEFT JOIN ink_series ins ON ins.id = oi.ink_series_id
        LEFT JOIN product_outbound_items poi ON poi.order_item_id = oi.id
        WHERE oi.order_id = ?
        GROUP BY oi.id, oi.product_id, oi.quantity, oi.price, p.name, p.spec, p.unit,
                 oi.ink_series_id, ins.code, ins.name, oi.bom_customized, oi.bom_note,
                 oi.packaging_option_id, oi.packaging_option_name
    `, orderID)
	if err != nil {
		return nil, err
	}

	var items []orderItemView
	for rows.Next() {
		var it orderItemView
		var customized int
		if err := rows.Scan(&it.OrderItemID, &it.ProductID, &it.Quantity, &it.Price, &it.ProductName, &it.Spec, &it.Unit,
			&it.InkSeriesID, &it.InkSeriesCode, &it.InkSeriesName, &customized, &it.BOMNote,
			&it.PackagingOptionID, &it.PackagingOptionName, &it.ShippedQuantity); err != nil {
			rows.Close()
			return nil, err
		}
		it.BOMCustomized = customized == 1
		it.RemainingQuantity = float64(it.Quantity) - it.ShippedQuantity
		if it.RemainingQuantity < 0 {
			it.RemainingQuantity = 0
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for i := range items {
		bomLines, err := models.GetOrderItemBOMSnapshot(items[i].OrderItemID)
		if err != nil {
			return nil, err
		}
		items[i].BOM = bomLines
		packagingLines, err := models.GetOrderItemPackagingSnapshot(items[i].OrderItemID)
		if err != nil {
			return nil, err
		}
		items[i].PackagingBOM = packagingLines
	}
	return items, nil
}

type orderShipmentItemView struct {
	OrderItemID         int                             `json:"order_item_id"`
	ProductID           int                             `json:"product_id"`
	ProductName         string                          `json:"product_name"`
	Spec                string                          `json:"spec"`
	Unit                string                          `json:"unit"`
	Quantity            float64                         `json:"quantity"`
	ShippedQuantity     float64                         `json:"shipped_quantity"`
	RemainingQuantity   float64                         `json:"remaining_quantity"`
	PackagingOptionID   int                             `json:"packaging_option_id"`
	PackagingOptionName string                          `json:"packaging_option_name"`
	PackagingBOM        []models.OrderItemPackagingLine `json:"packaging_bom"`
}

type shippableOrderView struct {
	ID                   int        `json:"id"`
	OrderNo              string     `json:"order_no"`
	CustomerName         string     `json:"customer_name"`
	OrderDate            *time.Time `json:"order_date"`
	ExpectedShippingDate *time.Time `json:"expected_shipping_date"`
	Status               int        `json:"status"`
	ItemCount            int        `json:"item_count"`
	TotalQuantity        float64    `json:"total_quantity"`
	ShippedQuantity      float64    `json:"shipped_quantity"`
}

func loadOrderShipmentItems(orderID int) ([]orderShipmentItemView, error) {
	rows, err := models.DB.Query(`
        SELECT oi.id, oi.product_id, p.name, COALESCE(p.spec, ''), COALESCE(p.unit, ''),
               oi.quantity, COALESCE(SUM(poi.quantity), 0) AS shipped_quantity,
               oi.packaging_option_id, COALESCE(oi.packaging_option_name, '')
        FROM order_items oi
        JOIN products p ON p.id = oi.product_id
        LEFT JOIN product_outbound_items poi ON poi.order_item_id = oi.id
        WHERE oi.order_id = ?
        GROUP BY oi.id, oi.product_id, p.name, p.spec, p.unit, oi.quantity,
                 oi.packaging_option_id, oi.packaging_option_name
        ORDER BY oi.id ASC
    `, orderID)
	if err != nil {
		return nil, err
	}

	var items []orderShipmentItemView
	for rows.Next() {
		var item orderShipmentItemView
		if err := rows.Scan(&item.OrderItemID, &item.ProductID, &item.ProductName, &item.Spec,
			&item.Unit, &item.Quantity, &item.ShippedQuantity,
			&item.PackagingOptionID, &item.PackagingOptionName); err != nil {
			rows.Close()
			return nil, err
		}
		item.RemainingQuantity = item.Quantity - item.ShippedQuantity
		if item.RemainingQuantity < 0 {
			item.RemainingQuantity = 0
		}
		item.PackagingBOM = []models.OrderItemPackagingLine{}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for i := range items {
		lines, err := models.GetOrderItemPackagingSnapshot(items[i].OrderItemID)
		if err != nil {
			return nil, err
		}
		items[i].PackagingBOM = lines
	}
	return items, nil
}

// ListShippableOrders 获取可生成送货单的订单。
func ListShippableOrders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	rows, err := models.DB.Query(`
        SELECT id, order_no, customer_name, order_date, expected_shipping_date, status
        FROM orders
        WHERE status IN (1, 2)
        ORDER BY id DESC
    `)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()

	var list []shippableOrderView
	for rows.Next() {
		var order shippableOrderView
		var orderDate, expectedDate sql.NullTime
		if err := rows.Scan(&order.ID, &order.OrderNo, &order.CustomerName, &orderDate, &expectedDate, &order.Status); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if orderDate.Valid {
			order.OrderDate = &orderDate.Time
		}
		if expectedDate.Valid {
			order.ExpectedShippingDate = &expectedDate.Time
		}
		items, err := loadOrderShipmentItems(order.ID)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		for _, item := range items {
			order.ItemCount++
			order.TotalQuantity += item.Quantity
			order.ShippedQuantity += item.ShippedQuantity
		}
		if order.TotalQuantity > order.ShippedQuantity+0.0005 {
			list = append(list, order)
		}
	}
	if err := rows.Err(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(list)
}

// GetOrderShipmentItems 获取订单的可发货明细与剩余数量。
func GetOrderShipmentItems(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	orderID, err := strconv.Atoi(r.URL.Query().Get("order_id"))
	if err != nil || orderID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Invalid order_id")
		return
	}

	var orderNo, customerName, freightPayment string
	var status int
	err = models.DB.QueryRow(`
        SELECT order_no, customer_name, status, COALESCE(freight_payment, '')
        FROM orders
        WHERE id = ?
    `, orderID).Scan(&orderNo, &customerName, &status, &freightPayment)
	if err == sql.ErrNoRows {
		writeJSONError(w, http.StatusNotFound, "订单不存在")
		return
	}
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if status != 1 && status != 2 {
		writeJSONError(w, http.StatusBadRequest, "当前订单状态不能生成送货单")
		return
	}

	items, err := loadOrderShipmentItems(orderID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	defaultSettlement := "现金"
	if strings.TrimSpace(freightPayment) == "到付" {
		defaultSettlement = "到付"
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"order_id":                  orderID,
		"order_no":                  orderNo,
		"customer_name":             customerName,
		"status":                    status,
		"default_settlement_method": defaultSettlement,
		"items":                     items,
	})
}

// customerOrderRow 客户详情页展示的关联订单行
type customerOrderRow struct {
	ID            int        `json:"id"`
	OrderNo       string     `json:"order_no"`
	OrderDate     *time.Time `json:"order_date"`
	TotalAmount   float64    `json:"total_amount"`
	Currency      string     `json:"currency"`
	Status        int        `json:"status"`
	PaymentStatus int        `json:"payment_status"`
	CreatedAt     time.Time  `json:"created_at"`
}

// GetCustomerOrders 获取某客户的关联订单列表（按订单行级权限过滤）
func GetCustomerOrders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	customerID, err := strconv.Atoi(r.URL.Query().Get("customer_id"))
	if err != nil || customerID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Invalid customer_id")
		return
	}
	customer, err := models.GetCustomerByID(customerID)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "客户不存在")
		return
	}
	user := CurrentUser(r)
	if !canViewCustomer(user, customer) {
		writeJSONError(w, http.StatusForbidden, "无权查看该客户")
		return
	}

	perms := PermissionsFor(user)
	viewAll := perms[PermOrderViewAll] || perms[PermOrderEditAll]
	query := `
        SELECT id, order_no, order_date, total_amount, currency, status, payment_status, created_at
        FROM orders
        WHERE customer_id = ? AND status <> 5`
	var args []interface{}
	args = append(args, customerID)
	if !viewAll {
		if user != nil {
			query += " AND (created_by_user_id = ? OR owner_user_id = ?)"
			args = append(args, user.ID, user.ID)
		} else {
			query += " AND 1=0"
		}
	}
	query += " ORDER BY id DESC"

	rows, err := models.DB.Query(query, args...)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()

	var list []customerOrderRow
	for rows.Next() {
		var row customerOrderRow
		var orderDate sql.NullTime
		if err := rows.Scan(&row.ID, &row.OrderNo, &orderDate, &row.TotalAmount, &row.Currency, &row.Status, &row.PaymentStatus, &row.CreatedAt); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if orderDate.Valid {
			row.OrderDate = &orderDate.Time
		}
		list = append(list, row)
	}
	if err := rows.Err(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(list)
}

// GetOrderDetail 获取订单详情（JSON）
func GetOrderDetail(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	id, err := strconv.Atoi(r.URL.Query().Get("id"))
	if err != nil || id <= 0 {
		http.Error(w, "Invalid id", http.StatusBadRequest)
		return
	}

	var order models.Order
	var orderDate sql.NullTime
	var expectedDate sql.NullTime
	var deliveryDate sql.NullTime
	var requiredDate sql.NullTime
	var logisticsDays int
	var createdByUser sql.NullInt64
	user := CurrentUser(r)
	err = models.DB.QueryRow(`
        SELECT id, order_no, customer_name, region, customer_address, customer_phone,
               order_date, expected_shipping_date, customer_required_date, logistics_days, delivery_date, total_amount, status, payment_status,
               prepared_by, created_by_user_id, owner_user_id, payment_settlement, freight_payment, freight_recovery, transport_method,
               customer_id, currency, trade_terms, shipping_mark,
               created_at, COALESCE(remark, '') AS remark, COALESCE((SELECT COALESCE(NULLIF(u2.display_name, ''), u2.username, '') FROM users u2 WHERE u2.id = orders.owner_user_id), '') AS owner_name,
               COALESCE((SELECT c.code FROM customers c WHERE c.id = orders.customer_id), '') AS customer_code,
               COALESCE((SELECT c.full_name FROM customers c WHERE c.id = orders.customer_id), '') AS customer_full_name
        FROM orders WHERE id = ?
    `, id).Scan(&order.ID, &order.OrderNo, &order.CustomerName, &order.Region, &order.CustomerAddress, &order.CustomerPhone,
		&orderDate, &expectedDate, &requiredDate, &logisticsDays, &deliveryDate, &order.TotalAmount, &order.Status, &order.PaymentStatus,
		&order.PreparedBy, &createdByUser, &order.OwnerUserID, &order.PaymentSettlement, &order.FreightPayment, &order.FreightRecovery, &order.TransportMethod,
		&order.CustomerID, &order.Currency, &order.TradeTerms, &order.ShippingMark, &order.CreatedAt, &order.Remark, &order.OwnerName, &order.CustomerCode, &order.CustomerFullName)
	if err != nil {
		http.Error(w, "Order not found", http.StatusNotFound)
		return
	}
	if orderDate.Valid {
		order.OrderDate = &orderDate.Time
	}
	if expectedDate.Valid {
		order.ExpectedShippingDate = &expectedDate.Time
	}
	if requiredDate.Valid {
		order.CustomerRequiredDate = &requiredDate.Time
	}
	order.LogisticsDays = logisticsDays
	if createdByUser.Valid {
		uid := int(createdByUser.Int64)
		order.CreatedByUserID = &uid
	}
	computeOrderWarning(&order, time.Now())
	if !canViewOrder(user, order.CreatedByUserID, &order.OwnerUserID) {
		http.Error(w, "Order not found", http.StatusNotFound)
		return
	}
	if deliveryDate.Valid {
		order.DeliveryDate = &deliveryDate.Time
	}

	items, err := getOrderItems(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"order": order,
		"items": items,
	})
}

// DeleteOrder 删除订单（先归还创建订单时扣减的成品库存和原材料库存，再删除订单及明细）
func DeleteOrder(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete && r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	id, err := strconv.Atoi(r.URL.Query().Get("id"))
	if err != nil || id <= 0 {
		http.Error(w, "Invalid id", http.StatusBadRequest)
		return
	}

	tx, err := models.DB.Begin()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	// 锁定订单行并读取当前状态，避免并发删除/取消时库存被重复归还。
	var status int
	err = tx.QueryRow("SELECT status FROM orders WHERE id = ? FOR UPDATE", id).Scan(&status)
	if err == sql.ErrNoRows {
		http.Error(w, "Order not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	var outboundCount int
	if err := tx.QueryRow("SELECT COUNT(*) FROM product_outbound WHERE order_id = ?", id).Scan(&outboundCount); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if outboundCount > 0 {
		http.Error(w, "该订单已有关联送货单，请先删除送货单后再删除订单", http.StatusBadRequest)
		return
	}

	// 已取消或草稿订单没有有效占用，删除时无需归还库存。
	if status != 4 && status != orderStatusDraft {
		if err := restoreOrderStock(tx, id); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}

	if _, err := tx.Exec("DELETE FROM inventory_reservations WHERE order_id = ?", id); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// 删除订单明细与订单主记录。
	if _, err := tx.Exec("DELETE FROM order_items WHERE order_id = ?", id); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if _, err := tx.Exec("DELETE FROM orders WHERE id = ?", id); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if err := tx.Commit(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"message": "Order deleted successfully"})
}

// restoreOrderStock 取消/删除订单时只释放订单占用，不修改实际库存。
func restoreOrderStock(tx *sql.Tx, orderID int) error {
	return models.ReleaseOrderReservationsTx(tx, orderID)
}

// deductOrderStock 恢复已取消订单时，按当前可用库存重新建立订单占用。
func deductOrderStock(tx *sql.Tx, orderID int) error {
	return models.ReactivateOrderReservationsTx(tx, orderID)
}

// UpdateOrder 更新订单信息（不修改明细）
func UpdateOrder(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut && r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		ID                   int    `json:"id"`
		CustomerName         string `json:"customer_name"`
		CustomerID           int    `json:"customer_id"`
		CustomerPhone        string `json:"customer_phone"`
		CustomerAddress      string `json:"customer_address"`
		OwnerUserID          int    `json:"owner_user_id"`
		Region               string `json:"region"`
		Currency             string `json:"currency"`
		TradeTerms           string `json:"trade_terms"`
		ShippingMark         string `json:"shipping_mark"`
		OrderDate            string `json:"order_date"`
		ExpectedShippingDate string `json:"expected_shipping_date"`
		CustomerRequiredDate string `json:"customer_required_date"`
		LogisticsDays        int    `json:"logistics_days"`
		PaymentStatus        int    `json:"payment_status"`
		PreparedBy           string `json:"prepared_by"`
		PaymentSettlement    string `json:"payment_settlement"`
		FreightPayment       string `json:"freight_payment"`
		FreightRecovery      string `json:"freight_recovery"`
		TransportMethod      string `json:"transport_method"`
		Remark               string `json:"remark"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if req.ID <= 0 {
		http.Error(w, "Invalid order ID", http.StatusBadRequest)
		return
	}
	req.CustomerName = strings.TrimSpace(req.CustomerName)
	req.CustomerPhone = strings.TrimSpace(req.CustomerPhone)
	req.CustomerAddress = strings.TrimSpace(req.CustomerAddress)
	if req.CustomerName == "" {
		http.Error(w, "Customer name is required", http.StatusBadRequest)
		return
	}

	orderDate, err := parsePurchaseDate(req.OrderDate)
	if err != nil {
		http.Error(w, "下单日期格式不正确", http.StatusBadRequest)
		return
	}
	customerRequiredDate, err := parsePurchaseDate(req.CustomerRequiredDate)
	if err != nil {
		http.Error(w, "客户需求到货日格式不正确", http.StatusBadRequest)
		return
	}
	logisticsDays := req.LogisticsDays
	if logisticsDays < 0 {
		logisticsDays = 0
	}

	expectedDate, err := parsePurchaseDate(req.ExpectedShippingDate)
	if err != nil {
		http.Error(w, "预计发货日期格式不正确", http.StatusBadRequest)
		return
	}

	preparedBy := strings.TrimSpace(req.PreparedBy)
	if preparedBy == "" {
		if user := CurrentUser(r); user != nil {
			preparedBy = user.DisplayName
			if preparedBy == "" {
				preparedBy = user.Username
			}
		}
	}
	paymentSettlement := orderOptionDefault(req.PaymentSettlement, "现付")
	freightPayment := orderOptionDefault(req.FreightPayment, "现付")
	freightRecovery := orderOptionDefault(req.FreightRecovery, "可回收")
	transportMethod := orderOptionDefault(req.TransportMethod, "物流")
	customerID := req.CustomerID
	if customerID < 0 {
		customerID = 0
	}
	currency := orderOptionDefault(req.Currency, "CNY")
	tradeTerms := strings.TrimSpace(req.TradeTerms)
	shippingMark := strings.TrimSpace(req.ShippingMark)

	ownerUserID := req.OwnerUserID
	if ownerUserID < 0 {
		ownerUserID = 0
	}

	var orderCreatedBy sql.NullInt64
	var orderOwner sql.NullInt64
	var currentStatus int
	var existingCustomerID int
	err = models.DB.QueryRow("SELECT status, created_by_user_id, owner_user_id, customer_id FROM orders WHERE id = ?", req.ID).Scan(&currentStatus, &orderCreatedBy, &orderOwner, &existingCustomerID)
	if err == sql.ErrNoRows {
		http.Error(w, "Order not found", http.StatusNotFound)
		return
	} else if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if !canEditOrder(CurrentUser(r), nullIntPtr(orderCreatedBy), nullIntPtr(orderOwner)) {
		writeJSONError(w, http.StatusForbidden, "没有权限修改该订单")
		return
	}
	if currentStatus == orderStatusDraft {
		writeJSONError(w, http.StatusBadRequest, "请通过创建订单页保存或提交草稿")
		return
	}
	if customerID > 0 && customerID != existingCustomerID {
		if err := verifyOrderCustomerExists(models.DB, customerID); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	_, err = models.DB.Exec(`
        UPDATE orders SET
            customer_name = ?,
            customer_id = ?,
            owner_user_id = ?,
            region = ?,
            customer_address = ?,
            customer_phone = ?,
            currency = ?,
            trade_terms = ?,
            shipping_mark = ?,
            order_date = ?,
            expected_shipping_date = ?,
            customer_required_date = ?,
            logistics_days = ?,
            payment_status = ?,
            prepared_by = ?,
            payment_settlement = ?,
            freight_payment = ?,
            freight_recovery = ?,
            transport_method = ?,
            remark = ?
        WHERE id = ?
    `, req.CustomerName, customerID, ownerUserID, req.Region, req.CustomerAddress, req.CustomerPhone, currency, tradeTerms, shippingMark, orderDate, expectedDate, customerRequiredDate, logisticsDays, req.PaymentStatus, preparedBy, paymentSettlement, freightPayment, freightRecovery, transportMethod, req.Remark, req.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"message": "Order updated successfully"})
}

// OrderDetailPage 渲染订单详情页面（用于打印）
func OrderDetailPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	id, err := strconv.Atoi(r.URL.Query().Get("id"))
	if err != nil || id <= 0 {
		http.Error(w, "Invalid order id", http.StatusBadRequest)
		return
	}

	var order models.Order
	var orderDate sql.NullTime
	var expectedDate sql.NullTime
	var deliveryDate sql.NullTime
	var requiredDate sql.NullTime
	var logisticsDays int
	var createdByUser sql.NullInt64
	user := CurrentUser(r)
	err = models.DB.QueryRow(`
        SELECT id, order_no, customer_name, region, customer_address, customer_phone,
               order_date, expected_shipping_date, customer_required_date, logistics_days, delivery_date, total_amount, status, payment_status,
               prepared_by, created_by_user_id, owner_user_id, payment_settlement, freight_payment, freight_recovery, transport_method,
               customer_id, currency, trade_terms, shipping_mark,
               created_at, COALESCE(remark, '') AS remark, COALESCE((SELECT COALESCE(NULLIF(u2.display_name, ''), u2.username, '') FROM users u2 WHERE u2.id = orders.owner_user_id), '') AS owner_name,
               COALESCE((SELECT c.code FROM customers c WHERE c.id = orders.customer_id), '') AS customer_code,
               COALESCE((SELECT c.full_name FROM customers c WHERE c.id = orders.customer_id), '') AS customer_full_name
        FROM orders WHERE id = ?
    `, id).Scan(&order.ID, &order.OrderNo, &order.CustomerName, &order.Region, &order.CustomerAddress, &order.CustomerPhone,
		&orderDate, &expectedDate, &requiredDate, &logisticsDays, &deliveryDate, &order.TotalAmount, &order.Status, &order.PaymentStatus,
		&order.PreparedBy, &createdByUser, &order.OwnerUserID, &order.PaymentSettlement, &order.FreightPayment, &order.FreightRecovery, &order.TransportMethod,
		&order.CustomerID, &order.Currency, &order.TradeTerms, &order.ShippingMark, &order.CreatedAt, &order.Remark, &order.OwnerName, &order.CustomerCode, &order.CustomerFullName)
	if err != nil {
		http.Error(w, "Order not found", http.StatusNotFound)
		return
	}
	if orderDate.Valid {
		order.OrderDate = &orderDate.Time
	}
	if expectedDate.Valid {
		order.ExpectedShippingDate = &expectedDate.Time
	}
	if requiredDate.Valid {
		order.CustomerRequiredDate = &requiredDate.Time
	}
	order.LogisticsDays = logisticsDays
	if createdByUser.Valid {
		uid := int(createdByUser.Int64)
		order.CreatedByUserID = &uid
	}
	computeOrderWarning(&order, time.Now())
	if !canViewOrder(user, order.CreatedByUserID, &order.OwnerUserID) {
		http.Error(w, "Order not found", http.StatusNotFound)
		return
	}
	if deliveryDate.Valid {
		order.DeliveryDate = &deliveryDate.Time
	}

	rows, err := models.DB.Query(`
        SELECT oi.product_id, oi.quantity, oi.price, p.name AS product_name,
               COALESCE(p.spec, '') AS spec, COALESCE(p.unit, '') AS unit,
               oi.ink_series_id, COALESCE(ins.code, '') AS ink_series_code,
               COALESCE(ins.name, '') AS ink_series_name,
               COALESCE(oi.packaging_option_name, '') AS packaging_option_name
        FROM order_items oi
        JOIN products p ON oi.product_id = p.id
        LEFT JOIN ink_series ins ON ins.id = oi.ink_series_id
        WHERE oi.order_id = ?
    `, id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	type Item struct {
		ProductID     int
		ProductName   string
		Spec          string
		Unit          string
		InkSeriesID   int
		InkSeriesCode string
		InkSeriesName string
		PackagingName string
		Quantity      int
		Price         float64
	}
	var items []Item
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.ProductID, &it.Quantity, &it.Price, &it.ProductName, &it.Spec, &it.Unit, &it.InkSeriesID, &it.InkSeriesCode, &it.InkSeriesName, &it.PackagingName); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		items = append(items, it)
	}
	if err = rows.Err(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	totalQuantity := 0
	for _, it := range items {
		totalQuantity += it.Quantity
	}

	outbounds, err := models.GetProductOutboundsByOrder(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	data := struct {
		Order         models.Order
		Items         []Item
		Outbounds     []models.ProductOutbound
		Now           time.Time
		TotalQuantity int
	}{
		Order:         order,
		Items:         items,
		Outbounds:     outbounds,
		Now:           time.Now(),
		TotalQuantity: totalQuantity,
	}

	tmpl := template.Must(template.New("order_detail.html").Funcs(utils.FuncMap()).ParseFiles("templates/order_detail.html"))
	err = tmpl.Execute(w, data)
	if err != nil {
		log.Printf("Template execution error: %v", err)
		http.Error(w, "Template error", http.StatusInternalServerError)
	}
}

// orderOptionDefault 货款结算/运费等下拉字段为空时使用默认值。
func orderOptionDefault(v, fallback string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return fallback
	}
	return v
}

// 预警阈值（可调整）：按“距客户需求到货日还剩几天”判断，距离 = 客户需求到货日 - 今天（负数表示已超过）。
const (
	// warnOrangeDays 距需求到货日 <= 该天数时显示“即将逾期”。
	warnOrangeDays = 2
	// warnYellowDays 距需求到货日 <= 该天数时显示“到货风险”。
	warnYellowDays = 5
)

// computeOrderWarning 按“距客户需求到货日剩余天数”计算预警等级，并兼顾“预计到货日（预计发货日+物流天数）晚于需求到货日”的排产风险。
// 优先级：严重逾期(red) > 即将逾期(orange) > 到货风险(yellow) > 正常(blue)。
// 已取消订单不预警；已发货订单不再按剩余天数报红/橙，只评估到货是否准时。
func computeOrderWarning(o *models.Order, today time.Time) {
	o.WarningLevel = ""
	o.WarningLabel = ""
	if o == nil || o.Status == 4 || o.Status == orderStatusDraft || o.CustomerRequiredDate == nil {
		return
	}
	shipped := o.Status == 3
	T := calendarDay(today)
	R := calendarDay(*o.CustomerRequiredDate)
	left := daysBetween(R, T) // 距客户需求到货日剩余天数（负数=已超过）
	if !shipped {
		switch {
		case left < 0:
			o.WarningLevel, o.WarningLabel = "red", "严重逾期"
			return
		case left <= warnOrangeDays:
			o.WarningLevel, o.WarningLabel = "orange", "即将逾期"
			return
		case left <= warnYellowDays:
			o.WarningLevel, o.WarningLabel = "yellow", "到货风险"
			return
		}
	}
	if o.ExpectedShippingDate != nil {
		S := calendarDay(*o.ExpectedShippingDate)
		if S.AddDate(0, 0, o.LogisticsDays).After(R) { // 预计到货日 > 需求到货日
			o.WarningLevel, o.WarningLabel = "yellow", "到货风险"
			return
		}
	}
	o.WarningLevel, o.WarningLabel = "blue", "正常"
}

// calendarDay 将时间归一到 UTC 零点，仅保留“日历日期”以消除时区差异，便于按天比较。
func calendarDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// daysBetween 返回 a - b 相差的日历天数。
func daysBetween(a, b time.Time) int {
	return int(calendarDay(a).Sub(calendarDay(b)).Hours() / 24)
}

// nullIntPtr 将 sql.NullInt64 转为 *int（空值返回 nil）。
func nullIntPtr(n sql.NullInt64) *int {
	if !n.Valid {
		return nil
	}
	v := int(n.Int64)
	return &v
}
