package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"load-testing-lab/internal/config"
)

func main() {
	if err := run(); err != nil {
		slog.Error("seed failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	productCount := flag.Int64("products", 10_000, "minimum number of products to create")
	flag.Parse()
	if *productCount <= 0 {
		return errors.New("products must be greater than zero")
	}

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	poolConfig, err := pgxpool.ParseConfig(cfg.Database.URL())
	if err != nil {
		return fmt.Errorf("parse database configuration: %w", err)
	}
	poolConfig.MaxConns = 1
	poolConfig.MinConns = 0

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return fmt.Errorf("create database pool: %w", err)
	}
	defer pool.Close()

	inserted, err := seedProducts(ctx, pool, *productCount)
	if err != nil {
		return err
	}
	logger.Info("seed completed", "requested_products", *productCount, "inserted_products", inserted)
	return nil
}

func seedProducts(ctx context.Context, pool *pgxpool.Pool, target int64) (inserted int64, err error) {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return 0, fmt.Errorf("begin seed transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	const advisoryLockID int64 = 6_571_991_411
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", advisoryLockID); err != nil {
		return 0, fmt.Errorf("lock seed operation: %w", err)
	}

	var current int64
	if err := tx.QueryRow(ctx, "SELECT COUNT(*) FROM products").Scan(&current); err != nil {
		return 0, fmt.Errorf("count products: %w", err)
	}
	if current >= target {
		if err := tx.Commit(ctx); err != nil {
			return 0, fmt.Errorf("commit seed transaction: %w", err)
		}
		return 0, nil
	}

	const insertProducts = `
		INSERT INTO products (name, price, stock)
		SELECT
			'Product ' || number,
			10000 + ((number * 7919) % 4990000),
			10 + ((number * 37) % 991)
		FROM generate_series($1::BIGINT, $2::BIGINT) AS number`
	command, err := tx.Exec(ctx, insertProducts, current+1, target)
	if err != nil {
		return 0, fmt.Errorf("insert products: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit seed transaction: %w", err)
	}
	return command.RowsAffected(), nil
}
