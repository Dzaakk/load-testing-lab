package model

type CreateOrderInput struct {
	ProductID int64 `json:"product_id"`
	Quantity  int32 `json:"quantity"`
}

type OrderResult struct {
	OrderID     int64 `json:"order_id"`
	ProductID   int64 `json:"product_id"`
	Quantity    int32 `json:"quantity"`
	TotalAmount int64 `json:"total_amount"`
}
