package database

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func Connect(ctx context.Context, url string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}

	for attempt := 1; attempt <= 10; attempt++ {
		err = pool.Ping(ctx)
		if err == nil {
			return pool, nil
		}
		slog.Warn("postgres is not ready yet", "attempt", attempt, "error", err)
		time.Sleep(2 * time.Second)
	}

	pool.Close()
	return nil, err
}

func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, schemaSQL); err != nil {
		return fmt.Errorf("apply schema: %w", err)
	}
	if _, err := pool.Exec(ctx, seedProductsSQL); err != nil {
		return fmt.Errorf("seed products: %w", err)
	}
	return nil
}
