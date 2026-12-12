package platform

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func NewPool(ctx context.Context, databaseURL string, poolCap int32) (*pgxpool.Pool, error) {
	poolConfig, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, errors.New("database configuration is invalid")
	}
	// Bound request concurrency at the database. Never raise a lower DSN limit.
	if poolCap > 0 && poolConfig.MaxConns > poolCap {
		if poolConfig.MinConns > poolCap || poolConfig.MinIdleConns > poolCap {
			return nil, errors.New("API_DB_POOL_CAP is below the configured database minimum")
		}
		poolConfig.MaxConns = poolCap
	}
	poolConfig.ConnConfig.ConnectTimeout = time.Second
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, errors.New("failed to initialize database pool")
	}
	return pool, nil
}
