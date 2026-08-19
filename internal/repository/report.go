package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"load-testing-lab/internal/model"
)

type ReportRepository struct {
	pool *pgxpool.Pool
}

func NewReportRepository(pool *pgxpool.Pool) *ReportRepository {
	return &ReportRepository{pool: pool}
}

func (r *ReportRepository) SalesSummary(ctx context.Context, from, to *time.Time) (model.SalesSummary, error) {
	const query = `
		SELECT
			COUNT(DISTINCT o.id),
			COUNT(oi.id),
			COALESCE(SUM(oi.quantity * oi.unit_price), 0)::BIGINT,
			COALESCE(AVG(o.total_amount), 0)::BIGINT
		FROM orders o
		JOIN order_items oi ON oi.order_id = o.id
		WHERE ($1::timestamptz IS NULL OR o.created_at >= $1)
		  AND ($2::timestamptz IS NULL OR o.created_at < $2)`

	var summary model.SalesSummary
	err := r.pool.QueryRow(ctx, query, from, to).Scan(
		&summary.TotalOrders,
		&summary.TotalItems,
		&summary.TotalRevenue,
		&summary.AverageOrderValue,
	)
	if err != nil {
		return model.SalesSummary{}, fmt.Errorf("get sales summary: %w", err)
	}
	return summary, nil
}
