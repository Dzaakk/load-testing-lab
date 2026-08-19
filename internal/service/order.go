package service

import (
	"context"

	"load-testing-lab/internal/model"
)

type orderCreator interface {
	Create(context.Context, model.CreateOrderInput) (model.OrderResult, error)
}

type OrderService struct {
	orders orderCreator
}

func NewOrderService(orders orderCreator) *OrderService {
	return &OrderService{orders: orders}
}

func (s *OrderService) Create(ctx context.Context, input model.CreateOrderInput) (model.OrderResult, error) {
	if input.ProductID <= 0 {
		return model.OrderResult{}, ErrInvalidProductID
	}
	if input.Quantity <= 0 {
		return model.OrderResult{}, ErrInvalidQuantity
	}
	return s.orders.Create(ctx, input)
}
