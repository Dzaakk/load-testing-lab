package model

type SalesSummary struct {
	TotalOrders       int64 `json:"total_orders"`
	TotalItems        int64 `json:"total_items"`
	TotalRevenue      int64 `json:"total_revenue"`
	AverageOrderValue int64 `json:"average_order_value"`
}
