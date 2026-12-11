package main

import (
	"log"
	"net/http"
	"order-system/handlers"
	"order-system/models"
	"os"
	"path/filepath"
)

// page 返回一个渲染指定模板文件（含 layout）的页面处理器，
// 数据中会自动注入当前登录用户与权限信息。
func page(files ...string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		handlers.RenderPage(w, r, files...)
	}
}

func main() {
	// 若可执行文件所在目录包含 templates（部署目录），则切换为该目录作为工作目录，
	// 避免 systemd/脚本从其它目录启动时找不到 templates/、static/、uploads/。
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		if _, err := os.Stat(filepath.Join(exeDir, "templates")); err == nil {
			if err := os.Chdir(exeDir); err == nil {
				log.Printf("工作目录已切换到程序所在目录: %s", exeDir)
			}
		}
	}

	// 初始化数据库（同时确保 users 表存在并写入默认账户）
	models.InitDB("root:Wxl111222@tcp(127.0.0.1:3306)/order_system?charset=utf8mb4&parseTime=True")

	// 静态文件
	http.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("./static"))))
	http.Handle("/uploads/", http.StripPrefix("/uploads/", http.FileServer(http.Dir("./uploads"))))

	// 登录相关（无需登录）
	http.HandleFunc("/login", handlers.LoginPage)
	http.HandleFunc("/api/login", handlers.Login)
	http.HandleFunc("/api/logout", handlers.Logout)

	// 页面路由（需登录）
	http.HandleFunc("/", handlers.RequireAuth(page("templates/layout.html", "templates/index.html")))
	http.HandleFunc("/orders", handlers.RequireAnyPermission(handlers.PermOrderViewOwn, handlers.PermOrderViewAll)(page("templates/layout.html", "templates/orders.html")))
	http.HandleFunc("/orders/form", handlers.RequireAnyPermission(handlers.PermOrderEditOwn, handlers.PermOrderEditAll)(page("templates/layout.html", "templates/order_form.html")))
	http.HandleFunc("/inventory", handlers.RequireAnyPermission(handlers.PermProductView, handlers.PermMaterialView)(page("templates/layout.html", "templates/inventory.html")))
	http.HandleFunc("/products", handlers.RequirePermission(handlers.PermProductView, page("templates/layout.html", "templates/products.html")))
	http.HandleFunc("/products/form", handlers.RequirePermission(handlers.PermProductManage, page("templates/layout.html", "templates/product_form.html")))
	http.HandleFunc("/product-series", handlers.RequirePermission(handlers.PermProductManage, page("templates/layout.html", "templates/product_series.html")))
	http.HandleFunc("/raw-materials", handlers.RequirePermission(handlers.PermMaterialView, page("templates/layout.html", "templates/raw_materials.html")))
	http.HandleFunc("/ink-series", handlers.RequirePermission(handlers.PermMaterialManage, page("templates/layout.html", "templates/ink_series.html")))
	http.HandleFunc("/analytics", handlers.RequirePermission(handlers.PermAnalyticsView, page("templates/layout.html", "templates/analytics.html")))
	http.HandleFunc("/purchase-materials", handlers.RequirePermission(handlers.PermPurchaseView, page("templates/layout.html", "templates/purchase_materials.html")))
	http.HandleFunc("/purchase-materials/form", handlers.RequirePermission(handlers.PermPurchaseManage, page("templates/layout.html", "templates/purchase_form.html")))
	http.HandleFunc("/expenses", handlers.RequirePermission(handlers.PermExpenseView, page("templates/layout.html", "templates/expenses.html")))
	http.HandleFunc("/expenses/form", handlers.RequirePermission(handlers.PermExpenseManage, page("templates/layout.html", "templates/expense_form.html")))
	http.HandleFunc("/customers", handlers.RequirePermission(handlers.PermCustomerView, page("templates/layout.html", "templates/customers.html")))
	http.HandleFunc("/customers/form", handlers.RequirePermission(handlers.PermCustomerManage, page("templates/layout.html", "templates/customer_form.html")))
	http.HandleFunc("/customers/detail", handlers.RequirePermission(handlers.PermCustomerView, page("templates/layout.html", "templates/customer_detail.html")))
	http.HandleFunc("/order/detail", handlers.RequireAnyPermission(handlers.PermOrderViewOwn, handlers.PermOrderViewAll)(handlers.OrderDetailPage))

	// 装箱单工具（独立页面，无需登录）
	http.HandleFunc("/packing-list", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "templates/Packing_List.html")
	})

	// 瓶子装箱模拟器（独立页面，无需登录）
	http.HandleFunc("/bottling-simulator", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "templates/Bottling_Simulator.html")
	})

	// 用户管理页面（仅管理员）
	http.HandleFunc("/users", handlers.RequirePermission(handlers.PermUserManage, page("templates/layout.html", "templates/users.html")))

	// 当前用户信息 / 修改密码（需登录）
	http.HandleFunc("/api/me", handlers.RequireAuth(handlers.CurrentUserInfo))
	http.HandleFunc("/api/search", handlers.RequireAuth(handlers.SearchAPI))
	http.HandleFunc("/api/change-password", handlers.RequireAuth(handlers.ChangePassword))
	http.HandleFunc("/api/change-name", handlers.RequireAuth(handlers.ChangeDisplayName))

	// API 路由 - 产品（列表/详情需登录，写操作需 product:manage 权限）
	http.HandleFunc("/api/products", handlers.RequireAnyPermission(handlers.PermProductView, handlers.PermOrderViewAll, handlers.PermOrderViewOwn)(handlers.ListProducts))
	http.HandleFunc("/api/products/get", handlers.RequireAnyPermission(handlers.PermProductView, handlers.PermOrderViewAll, handlers.PermOrderViewOwn)(handlers.GetProduct))
	http.HandleFunc("/api/products/add", handlers.RequirePermission(handlers.PermProductManage, handlers.AddProduct))
	http.HandleFunc("/api/products/update", handlers.RequirePermission(handlers.PermProductManage, handlers.UpdateProduct))
	http.HandleFunc("/api/products/delete", handlers.RequirePermission(handlers.PermProductManage, handlers.DeleteProduct))
	http.HandleFunc("/api/production", handlers.RequirePermission(handlers.PermProductManage, handlers.ProduceProduct))
	http.HandleFunc("/api/production/orders", handlers.RequirePermission(handlers.PermProductManage, handlers.ListProductionOrders))
	// API 路由 - 产品系列、墨水系列和 BOM 配置
	http.HandleFunc("/api/product-series", handlers.RequireAnyPermission(handlers.PermProductView, handlers.PermOrderViewAll, handlers.PermOrderViewOwn)(handlers.ListProductSeriesAPI))
	http.HandleFunc("/api/product-series/get", handlers.RequireAnyPermission(handlers.PermProductView, handlers.PermOrderViewAll, handlers.PermOrderViewOwn)(handlers.GetProductSeriesAPI))
	http.HandleFunc("/api/product-series/create", handlers.RequirePermission(handlers.PermProductManage, handlers.CreateProductSeriesAPI))
	http.HandleFunc("/api/product-series/update", handlers.RequirePermission(handlers.PermProductManage, handlers.UpdateProductSeriesAPI))
	http.HandleFunc("/api/product-series/status", handlers.RequirePermission(handlers.PermProductManage, handlers.SetProductSeriesStatusAPI))
	http.HandleFunc("/api/product-series/delete", handlers.RequirePermission(handlers.PermProductManage, handlers.DeleteProductSeriesAPI))
	http.HandleFunc("/api/product-series/versions", handlers.RequirePermission(handlers.PermProductManage, handlers.GetProductSeriesVersionsAPI))
	http.HandleFunc("/api/product-series/rollback", handlers.RequirePermission(handlers.PermProductManage, handlers.RollbackProductSeriesVersionAPI))
	http.HandleFunc("/api/product-series/bom", handlers.RequirePermission(handlers.PermProductManage, handlers.ReplaceProductSeriesBOMAPI))
	http.HandleFunc("/api/product-series/bom-items", handlers.RequirePermission(handlers.PermProductManage, handlers.GetProductSeriesBOMAPI))
	http.HandleFunc("/api/product-series/bind-products", handlers.RequirePermission(handlers.PermProductManage, handlers.BindProductsToProductSeriesAPI))
	http.HandleFunc("/api/ink-series", handlers.RequireAnyPermission(handlers.PermMaterialView, handlers.PermProductView)(handlers.ListInkSeriesAPI))
	http.HandleFunc("/api/ink-series/get", handlers.RequireAnyPermission(handlers.PermMaterialView, handlers.PermProductView)(handlers.GetInkSeriesAPI))
	http.HandleFunc("/api/ink-series/create", handlers.RequirePermission(handlers.PermMaterialManage, handlers.CreateInkSeriesAPI))
	http.HandleFunc("/api/ink-series/update", handlers.RequirePermission(handlers.PermMaterialManage, handlers.UpdateInkSeriesAPI))
	http.HandleFunc("/api/ink-series/status", handlers.RequirePermission(handlers.PermMaterialManage, handlers.SetInkSeriesStatusAPI))
	http.HandleFunc("/api/ink-series/delete", handlers.RequirePermission(handlers.PermMaterialManage, handlers.DeleteInkSeriesAPI))
	http.HandleFunc("/api/ink-series/batch-replace", handlers.RequirePermission(handlers.PermProductManage, handlers.BatchReplaceInkSeriesAPI))
	http.HandleFunc("/api/products/bom-preview", handlers.RequireAnyPermission(handlers.PermProductView, handlers.PermOrderViewAll, handlers.PermOrderViewOwn)(handlers.PreviewProductBOMAPI))
	http.HandleFunc("/api/products/ink-bom", handlers.RequireAnyPermission(handlers.PermProductView, handlers.PermOrderViewAll, handlers.PermOrderViewOwn)(handlers.GetProductInkBOMAPI))
	http.HandleFunc("/api/orders/item-bom", handlers.RequireAnyPermission(handlers.PermOrderViewOwn, handlers.PermOrderViewAll)(handlers.GetOrderItemBOMAPI))
	http.HandleFunc("/api/orders/item-bom/versions", handlers.RequireAnyPermission(handlers.PermOrderViewOwn, handlers.PermOrderViewAll)(handlers.GetOrderItemBOMVersionsAPI))
	http.HandleFunc("/api/orders/item-bom/preview", handlers.RequireAnyPermission(handlers.PermOrderEditOwn, handlers.PermOrderEditAll)(handlers.PreviewOrderItemBOMRevisionAPI))
	http.HandleFunc("/api/orders/item-bom/revision", handlers.RequireAnyPermission(handlers.PermOrderEditOwn, handlers.PermOrderEditAll)(handlers.ReviseOrderItemBOMAPI))
	http.HandleFunc("/outbound/detail", handlers.RequirePermission(handlers.PermProductView, handlers.ProductOutboundPrintPage))
	http.HandleFunc("/api/outbounds/list", handlers.RequirePermission(handlers.PermProductView, handlers.ListProductOutbounds))
	http.HandleFunc("/api/outbounds/by-order", handlers.RequirePermission(handlers.PermProductView, handlers.ListProductOutboundsByOrder))
	http.HandleFunc("/api/outbounds/create", handlers.RequirePermission(handlers.PermProductManage, handlers.CreateProductOutbound))
	http.HandleFunc("/api/outbounds/logistics", handlers.RequirePermission(handlers.PermProductManage, handlers.UpdateProductOutboundLogistics))
	http.HandleFunc("/api/outbounds/delete", handlers.RequirePermission(handlers.PermProductManage, handlers.DeleteProductOutbound))

	// API 路由 - 订单
	http.HandleFunc("/api/orders", handlers.RequireAnyPermission(handlers.PermOrderEditOwn, handlers.PermOrderEditAll)(handlers.CreateOrder))
	http.HandleFunc("/api/orders/list", handlers.RequireAnyPermission(handlers.PermOrderViewOwn, handlers.PermOrderViewAll)(handlers.GetOrders))
	http.HandleFunc("/api/customers/orders", handlers.RequireAnyPermission(handlers.PermOrderViewOwn, handlers.PermOrderViewAll)(handlers.GetCustomerOrders))
	http.HandleFunc("/api/orders/detail", handlers.RequireAnyPermission(handlers.PermOrderViewOwn, handlers.PermOrderViewAll)(handlers.GetOrderDetail))
	http.HandleFunc("/api/orders/summary", handlers.RequireAnyPermission(handlers.PermOrderViewOwn, handlers.PermOrderViewAll)(handlers.GetOrderSummary))
	http.HandleFunc("/api/analytics", handlers.RequirePermission(handlers.PermAnalyticsView, handlers.GetAnalyticsOverview))
	http.HandleFunc("/api/orders/shippable", handlers.RequirePermission(handlers.PermProductView, handlers.ListShippableOrders))
	http.HandleFunc("/api/orders/shipment-items", handlers.RequirePermission(handlers.PermProductView, handlers.GetOrderShipmentItems))
	http.HandleFunc("/api/orders/status", handlers.RequireAnyPermission(handlers.PermOrderEditOwn, handlers.PermOrderEditAll)(handlers.UpdateOrderStatus))
	http.HandleFunc("/api/orders/delete", handlers.RequirePermission(handlers.PermOrderEditAll, handlers.DeleteOrder))
	http.HandleFunc("/api/orders/update", handlers.RequireAnyPermission(handlers.PermOrderEditOwn, handlers.PermOrderEditAll)(handlers.UpdateOrder))

	// API 路由 - 客户
	http.HandleFunc("/api/customers", handlers.RequireAnyPermission(handlers.PermCustomerView, handlers.PermOrderViewAll, handlers.PermOrderViewOwn)(handlers.ListCustomers))
	http.HandleFunc("/api/customers/get", handlers.RequireAnyPermission(handlers.PermCustomerView, handlers.PermOrderViewAll, handlers.PermOrderViewOwn)(handlers.GetCustomer))
	http.HandleFunc("/api/customers/add", handlers.RequirePermission(handlers.PermCustomerManage, handlers.AddCustomer))
	http.HandleFunc("/api/customers/update", handlers.RequirePermission(handlers.PermCustomerManage, handlers.UpdateCustomer))
	http.HandleFunc("/api/customers/delete", handlers.RequirePermission(handlers.PermCustomerManage, handlers.DeleteCustomer))
	http.HandleFunc("/api/customers/contacts", handlers.RequirePermission(handlers.PermCustomerView, handlers.ListCustomerContacts))
	http.HandleFunc("/api/customers/contacts/add", handlers.RequirePermission(handlers.PermCustomerManage, handlers.AddCustomerContact))
	http.HandleFunc("/api/customers/contacts/update", handlers.RequirePermission(handlers.PermCustomerManage, handlers.UpdateCustomerContact))
	http.HandleFunc("/api/customers/contacts/delete", handlers.RequirePermission(handlers.PermCustomerManage, handlers.DeleteCustomerContact))
	http.HandleFunc("/api/customers/attachments", handlers.RequirePermission(handlers.PermCustomerView, handlers.ListCustomerAttachments))
	http.HandleFunc("/api/customers/attachments/upload", handlers.RequirePermission(handlers.PermCustomerManage, handlers.UploadCustomerAttachment))
	http.HandleFunc("/api/customers/attachments/delete", handlers.RequirePermission(handlers.PermCustomerManage, handlers.DeleteCustomerAttachment))

	// API 路由 - 采购物料
	http.HandleFunc("/api/purchase-materials", handlers.RequirePermission(handlers.PermPurchaseView, handlers.ListPurchaseMaterials))
	http.HandleFunc("/api/purchase-materials/demand", handlers.RequirePermission(handlers.PermPurchaseView, handlers.GetPurchaseDemand))
	http.HandleFunc("/api/purchase-materials/raw-material-options", handlers.RequirePermission(handlers.PermPurchaseView, handlers.ListPurchaseRawMaterialOptions))
	http.HandleFunc("/api/purchase-materials/summary", handlers.RequirePermission(handlers.PermPurchaseView, handlers.GetPurchaseMaterialsSummary))
	http.HandleFunc("/api/purchase-materials/get", handlers.RequirePermission(handlers.PermPurchaseView, handlers.GetPurchaseMaterial))
	http.HandleFunc("/api/purchase-materials/add", handlers.RequirePermission(handlers.PermPurchaseManage, handlers.AddPurchaseMaterial))
	http.HandleFunc("/api/purchase-materials/update", handlers.RequirePermission(handlers.PermPurchaseManage, handlers.UpdatePurchaseMaterial))
	http.HandleFunc("/api/purchase-materials/delete", handlers.RequirePermission(handlers.PermPurchaseManage, handlers.DeletePurchaseMaterial))
	http.HandleFunc("/api/purchase-materials/upload", handlers.RequirePermission(handlers.PermPurchaseManage, handlers.UploadPurchaseReceipt))

	// API 路由 - 费用管理
	http.HandleFunc("/api/expenses", handlers.RequirePermission(handlers.PermExpenseView, handlers.ListExpenses))
	http.HandleFunc("/api/expenses/get", handlers.RequirePermission(handlers.PermExpenseView, handlers.GetExpense))
	http.HandleFunc("/api/expenses/add", handlers.RequirePermission(handlers.PermExpenseManage, handlers.AddExpense))
	http.HandleFunc("/api/expenses/update", handlers.RequirePermission(handlers.PermExpenseManage, handlers.UpdateExpense))
	http.HandleFunc("/api/expenses/delete", handlers.RequirePermission(handlers.PermExpenseManage, handlers.DeleteExpense))
	http.HandleFunc("/api/expenses/upload", handlers.RequirePermission(handlers.PermExpenseManage, handlers.UploadExpenseVoucher))

	// API 路由 - 原材料（列表/详情/预警需登录，写操作需 material:manage 权限）
	http.HandleFunc("/api/raw-materials", handlers.RequireAnyPermission(handlers.PermMaterialView, handlers.PermProductView)(handlers.ListRawMaterials))
	http.HandleFunc("/api/raw-materials/get", handlers.RequireAnyPermission(handlers.PermMaterialView, handlers.PermProductView)(handlers.GetRawMaterial))
	http.HandleFunc("/api/raw-materials/add", handlers.RequirePermission(handlers.PermMaterialManage, handlers.AddRawMaterial))
	http.HandleFunc("/api/raw-materials/batch-options", handlers.RequirePermission(handlers.PermMaterialManage, handlers.ListRawMaterialBatchSeriesOptions))
	http.HandleFunc("/api/raw-materials/batch-add", handlers.RequirePermission(handlers.PermMaterialManage, handlers.AddRawMaterials))
	http.HandleFunc("/api/raw-materials/update", handlers.RequirePermission(handlers.PermMaterialManage, handlers.UpdateRawMaterial))
	http.HandleFunc("/api/raw-materials/upload", handlers.RequirePermission(handlers.PermMaterialManage, handlers.UploadRawMaterialImages))
	http.HandleFunc("/api/raw-materials/delete", handlers.RequirePermission(handlers.PermMaterialManage, handlers.DeleteRawMaterial))
	http.HandleFunc("/api/raw-materials/inbound", handlers.RequirePermission(handlers.PermMaterialManage, handlers.RawMaterialInbound))
	http.HandleFunc("/api/raw-materials/outbound", handlers.RequirePermission(handlers.PermMaterialManage, handlers.RawMaterialOutbound))
	http.HandleFunc("/api/raw-materials/low-stock", handlers.RequireAnyPermission(handlers.PermMaterialView, handlers.PermProductView)(handlers.GetLowStockRawMaterials))
	http.HandleFunc("/api/stock-movements", handlers.RequireAnyPermission(handlers.PermMaterialView, handlers.PermProductView, handlers.PermPurchaseView)(handlers.ListStockMovements))

	// API 路由 - 库存盘点
	http.HandleFunc("/api/stocktakes/list", handlers.RequireAnyPermission(handlers.PermProductView, handlers.PermMaterialView)(handlers.ListStocktakes))
	http.HandleFunc("/api/stocktakes/get", handlers.RequireAnyPermission(handlers.PermProductView, handlers.PermMaterialView)(handlers.GetStocktake))
	http.HandleFunc("/api/stocktakes/create", handlers.RequireAnyPermission(handlers.PermProductManage, handlers.PermMaterialManage)(handlers.CreateStocktake))
	http.HandleFunc("/api/stocktakes/update", handlers.RequireAnyPermission(handlers.PermProductManage, handlers.PermMaterialManage)(handlers.UpdateStocktake))
	http.HandleFunc("/api/stocktakes/submit", handlers.RequireAnyPermission(handlers.PermProductManage, handlers.PermMaterialManage)(handlers.SubmitStocktake))
	http.HandleFunc("/api/stocktakes/post", handlers.RequireAnyPermission(handlers.PermProductManage, handlers.PermMaterialManage)(handlers.PostStocktake))
	http.HandleFunc("/api/stocktakes/cancel", handlers.RequireAnyPermission(handlers.PermProductManage, handlers.PermMaterialManage)(handlers.CancelStocktake))

	// API 路由 - 用户管理（仅管理员）
	http.HandleFunc("/api/users", handlers.RequirePermission(handlers.PermUserManage, handlers.ListUsers))
	http.HandleFunc("/api/users/options", handlers.RequireAuth(handlers.UserOptions))
	http.HandleFunc("/api/users/add", handlers.RequirePermission(handlers.PermUserManage, handlers.AddUser))
	http.HandleFunc("/api/users/delete", handlers.RequirePermission(handlers.PermUserManage, handlers.DeleteUser))
	http.HandleFunc("/api/users/reset-password", handlers.RequirePermission(handlers.PermUserManage, handlers.ResetPassword))
	http.HandleFunc("/api/users/permissions", handlers.RequirePermission(handlers.PermUserManage, handlers.SaveUserPermissions))

	os.MkdirAll("uploads/payment_receipts", 0755)
	os.MkdirAll("uploads/expense_vouchers", 0755)
	os.MkdirAll("uploads/raw_material_images", 0755)
	log.Println("Server started at :6688")
	log.Fatal(http.ListenAndServe(":6688", nil))
}
