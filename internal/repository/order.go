package repository

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"load-testing-lab/internal/model"
)

type OrderRepository struct {
	pool *pgxpool.Pool
}

func NewOrderRepository(pool *pgxpool.Pool) *OrderRepository {
	return &OrderRepository{pool: pool}
}

func (r *OrderRepository) Create(ctx context.Context, input model.CreateOrderInput) (result model.OrderResult, err error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return model.OrderResult{}, fmt.Errorf("begin order transaction: %w", err)
	}
	defer func() {
		rollbackErr := tx.Rollback(ctx)
		if rollbackErr != nil && !errors.Is(rollbackErr, pgx.ErrTxClosed) && err == nil {
			err = fmt.Errorf("rollback order transaction: %w", rollbackErr)
		}
	}()

	const lockProduct = `
		SELECT price, stock
		FROM products
		WHERE id = $1
		FOR UPDATE`

	var unitPrice int64
	var stock int32
	if err := tx.QueryRow(ctx, lockProduct, input.ProductID).Scan(&unitPrice, &stock); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.OrderResult{}, ErrProductNotFound
		}
		return model.OrderResult{}, fmt.Errorf("lock product: %w", err)
	}
	if stock < input.Quantity {
		return model.OrderResult{}, ErrInsufficientStock
	}
	if input.Quantity > 0 && unitPrice > math.MaxInt64/int64(input.Quantity) {
		return model.OrderResult{}, errors.New("order total exceeds maximum value")
	}

	totalAmount := unitPrice * int64(input.Quantity)
	const insertOrder = `
		INSERT INTO orders (total_amount)
		VALUES ($1)
		RETURNING id`

	var orderID int64
	if err := tx.QueryRow(ctx, insertOrder, totalAmount).Scan(&orderID); err != nil {
		return model.OrderResult{}, fmt.Errorf("insert order: %w", err)
	}

	const insertOrderItem = `
		INSERT INTO order_items (order_id, product_id, quantity, unit_price)
		VALUES ($1, $2, $3, $4)`
	if _, err := tx.Exec(ctx, insertOrderItem, orderID, input.ProductID, input.Quantity, unitPrice); err != nil {
		return model.OrderResult{}, fmt.Errorf("insert order item: %w", err)
	}

	const decrementStock = `
		UPDATE products
		SET stock = stock - $1
		WHERE id = $2`
	if _, err := tx.Exec(ctx, decrementStock, input.Quantity, input.ProductID); err != nil {
		return model.OrderResult{}, fmt.Errorf("decrement product stock: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return model.OrderResult{}, fmt.Errorf("commit order transaction: %w", err)
	}

	return model.OrderResult{
		OrderID:     orderID,
		ProductID:   input.ProductID,
		Quantity:    input.Quantity,
		TotalAmount: totalAmount,
	}, nil
}
