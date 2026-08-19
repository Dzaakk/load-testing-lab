package service

import "errors"

var (
	ErrInvalidProductID = errors.New("product_id must be greater than zero")
	ErrInvalidQuantity  = errors.New("quantity must be greater than zero")
	ErrInvalidDateRange = errors.New("from must be earlier than to")
)
