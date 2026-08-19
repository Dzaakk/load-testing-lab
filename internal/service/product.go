package service

import (
	"context"

	"load-testing-lab/internal/model"
)

type productReader interface {
	GetByID(context.Context, int64) (model.Product, error)
}

type ProductService struct {
	products productReader
}

func NewProductService(products productReader) *ProductService {
	return &ProductService{products: products}
}

func (s *ProductService) GetByID(ctx context.Context, id int64) (model.Product, error) {
	if id <= 0 {
		return model.Product{}, ErrInvalidProductID
	}
	return s.products.GetByID(ctx, id)
}
