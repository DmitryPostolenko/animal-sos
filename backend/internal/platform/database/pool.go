// Package database opens pools for the process and exposes a readiness probe.
package database

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/jackc/pgx/v5/pgxpool"
)

func NewPool(ctx context.Context, databaseURL string, poolCap int32) (*pgxpool.Pool, error) {
	return newPool(ctx, databaseURL, poolCap, time.Second)
}

// MaintenancePool preserves the configured connection timeout for offline commands.
func MaintenancePool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	return newPool(ctx, databaseURL, 0, 0)
}

func newPool(ctx context.Context, databaseURL string, poolCap int32, timeout time.Duration) (*pgxpool.Pool, error) {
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
	if timeout > 0 {
		poolConfig.ConnConfig.ConnectTimeout = timeout
	}
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, errors.New("failed to initialize database pool")
	}
	return pool, nil
}

func Readiness(pool *pgxpool.Pool) func(context.Context) bool {
	queries := sqlc.New(pool)
	return func(ctx context.Context) bool {
		ctx, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		result, err := queries.CheckReadiness(ctx)
		return err == nil && result.PostgisVersion != "" && result.SchemaReady
	}
}
