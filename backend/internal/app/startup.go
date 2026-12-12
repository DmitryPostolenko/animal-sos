// Package app wires the API and background processes to their dependencies.
package app

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/config"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

type process struct {
	cfg    config.Settings
	pool   *pgxpool.Pool
	logger *slog.Logger
	router *gin.Engine
	jobs   []func(context.Context)
}

func loggerFor(kind config.Role) *slog.Logger {
	return slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", kind)
}

func run(kind config.Role, args []string, configure func(context.Context, *process) error) int {
	logger := loggerFor(kind)
	if len(args) > 0 {
		if len(args) != 1 || args[0] != "healthcheck" {
			logger.Error("unsupported arguments")
			return 1
		}
		if platform.LocalReady() {
			return 0
		}
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := start(ctx, kind, logger, configure); err != nil {
		logger.Error(err.Error())
		return 1
	}
	return 0
}

func start(ctx context.Context, kind config.Role, logger *slog.Logger, configure func(context.Context, *process) error) error {
	cfg, err := config.Load(kind)
	if err != nil {
		return err
	}
	pool, err := platform.NewPool(ctx, cfg.DatabaseURL, cfg.APIPoolCap)
	if err != nil {
		return err
	}
	defer pool.Close()
	gin.SetMode(gin.ReleaseMode)
	router, closeIdle, err := platform.NewRouter(logger, databaseCheck(sqlc.New(pool)), cfg.WorkerReadyURL, cfg.TrustedProxyIPs)
	if err != nil {
		return err
	}
	defer closeIdle()
	p := &process{cfg: cfg, pool: pool, logger: logger, router: router}
	if err := configure(ctx, p); err != nil {
		return err
	}
	p.jobs = append(p.jobs, func(ctx context.Context) { reportMetrics(ctx, kind, pool, logger) })
	return platform.Serve(ctx, router, logger.With("environment", cfg.Environment), p.jobs...)
}

func databaseCheck(queries *sqlc.Queries) func(context.Context) bool {
	return func(ctx context.Context) bool {
		ctx, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		result, err := queries.CheckReadiness(ctx)
		return err == nil && result.PostgisVersion != "" && result.SchemaReady
	}
}
