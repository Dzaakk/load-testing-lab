package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"load-testing-lab/internal/model"
)

func TestRepositoriesIntegration(t *testing.T) {
	pool := newIntegrationTestPool(t)
	products := NewProductRepository(pool)
	orders := NewOrderRepository(pool)

	t.Run("get product", func(t *testing.T) {
		productID := insertTestProduct(t, pool, "Read Product", 125_000, 8)

		product, err := products.GetByID(context.Background(), productID)
		if err != nil {
			t.Fatalf("GetByID() error = %v", err)
		}
		if product.ID != productID || product.Name != "Read Product" || product.Price != 125_000 || product.Stock != 8 {
			t.Fatalf("GetByID() = %+v, want inserted product", product)
		}
	})

	t.Run("create order decrements stock", func(t *testing.T) {
		productID := insertTestProduct(t, pool, "Order Product", 50_000, 5)

		result, err := orders.Create(context.Background(), model.CreateOrderInput{ProductID: productID, Quantity: 2})
		if err != nil {
			t.Fatalf("Create() error = %v", err)
		}
		if result.ProductID != productID || result.Quantity != 2 || result.TotalAmount != 100_000 {
			t.Fatalf("Create() = %+v, want product=%d quantity=2 total=100000", result, productID)
		}

		var stock int32
		if err := pool.QueryRow(context.Background(), "SELECT stock FROM products WHERE id = $1", productID).Scan(&stock); err != nil {
			t.Fatalf("query stock: %v", err)
		}
		if stock != 3 {
			t.Fatalf("stock = %d, want 3", stock)
		}
	})

	t.Run("failed order rolls back", func(t *testing.T) {
		productID := insertTestProduct(t, pool, "Rollback Product", 75_000, 5)
		var ordersBefore int
		if err := pool.QueryRow(context.Background(), "SELECT COUNT(*) FROM orders").Scan(&ordersBefore); err != nil {
			t.Fatalf("count orders before failure: %v", err)
		}

		_, err := orders.Create(context.Background(), model.CreateOrderInput{ProductID: productID, Quantity: 0})
		if err == nil {
			t.Fatal("Create() error = nil, want order item constraint error")
		}

		var ordersAfter int
		if err := pool.QueryRow(context.Background(), "SELECT COUNT(*) FROM orders").Scan(&ordersAfter); err != nil {
			t.Fatalf("count orders after failure: %v", err)
		}
		if ordersAfter != ordersBefore {
			t.Fatalf("orders after failure = %d, want unchanged count %d", ordersAfter, ordersBefore)
		}

		var stock int32
		if err := pool.QueryRow(context.Background(), "SELECT stock FROM products WHERE id = $1", productID).Scan(&stock); err != nil {
			t.Fatalf("query stock: %v", err)
		}
		if stock != 5 {
			t.Fatalf("stock = %d, want 5", stock)
		}
	})

	t.Run("concurrent orders do not oversell", func(t *testing.T) {
		const (
			initialStock = int32(10)
			workers      = 20
		)
		productID := insertTestProduct(t, pool, "Contended Product", 10_000, initialStock)

		start := make(chan struct{})
		var successes atomic.Int32
		errorsChannel := make(chan error, workers)
		var waitGroup sync.WaitGroup
		waitGroup.Add(workers)
		for range workers {
			go func() {
				defer waitGroup.Done()
				<-start
				_, err := orders.Create(context.Background(), model.CreateOrderInput{ProductID: productID, Quantity: 1})
				switch {
				case err == nil:
					successes.Add(1)
				case errors.Is(err, ErrInsufficientStock):
				default:
					errorsChannel <- err
				}
			}()
		}
		close(start)
		waitGroup.Wait()
		close(errorsChannel)

		for err := range errorsChannel {
			t.Errorf("concurrent Create() returned unexpected error: %v", err)
		}
		if got := successes.Load(); got != initialStock {
			t.Fatalf("successful orders = %d, want %d", got, initialStock)
		}

		var stock int32
		if err := pool.QueryRow(context.Background(), "SELECT stock FROM products WHERE id = $1", productID).Scan(&stock); err != nil {
			t.Fatalf("query stock: %v", err)
		}
		if stock != 0 {
			t.Fatalf("stock = %d, want 0", stock)
		}
	})
}

func newIntegrationTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping PostgreSQL integration tests")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)

	adminPool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("create admin pool: %v", err)
	}
	t.Cleanup(adminPool.Close)

	schema := fmt.Sprintf("loadtest_%d", time.Now().UnixNano())
	identifier := pgx.Identifier{schema}.Sanitize()
	if _, err := adminPool.Exec(ctx, "CREATE SCHEMA "+identifier); err != nil {
		t.Fatalf("create test schema: %v", err)
	}
	t.Cleanup(func() {
		cleanupContext, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanupCancel()
		if _, err := adminPool.Exec(cleanupContext, "DROP SCHEMA "+identifier+" CASCADE"); err != nil {
			t.Errorf("drop test schema: %v", err)
		}
	})

	poolConfig, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		t.Fatalf("parse database URL: %v", err)
	}
	poolConfig.MaxConns = 20
	poolConfig.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		t.Fatalf("create test pool: %v", err)
	}
	t.Cleanup(pool.Close)

	migration, err := os.ReadFile("../../migrations/000001_init.up.sql")
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	for _, statement := range strings.Split(string(migration), ";") {
		if strings.TrimSpace(statement) == "" {
			continue
		}
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("apply migration statement: %v", err)
		}
	}
	return pool
}

func insertTestProduct(t *testing.T, pool *pgxpool.Pool, name string, price int64, stock int32) int64 {
	t.Helper()

	var id int64
	err := pool.QueryRow(context.Background(), `
		INSERT INTO products (name, price, stock)
		VALUES ($1, $2, $3)
		RETURNING id`, name, price, stock).Scan(&id)
	if err != nil {
		t.Fatalf("insert product: %v", err)
	}
	return id
}
