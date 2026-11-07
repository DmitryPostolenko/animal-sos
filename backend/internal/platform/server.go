package platform

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/publicconfig"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Service string

const (
	API    Service = "api"
	Worker Service = "worker"

	listenAddress = "0.0.0.0:8080"
)

// Run starts the service or executes the local readiness probe.
func Run(service Service) int {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", service)
	switch {
	case len(os.Args) == 1:
		if err := serve(service, logger); err != nil {
			logger.Error(err.Error())
			return 1
		}
		return 0
	case len(os.Args) == 2 && os.Args[1] == "healthcheck":
		client := readinessClient(3 * time.Second)
		defer client.CloseIdleConnections()
		if httpReady(context.Background(), client, "http://127.0.0.1:8080/readyz") {
			return 0
		}
		return 1
	default:
		logger.Error("unsupported arguments")
		return 1
	}
}

func serve(service Service, logger *slog.Logger) error {
	cfg, err := loadConfig(service)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	poolConfig, err := pgxpool.ParseConfig(cfg.databaseURL)
	if err != nil {
		return errors.New("database configuration is invalid")
	}
	poolConfig.ConnConfig.ConnectTimeout = time.Second
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return errors.New("failed to initialize database pool")
	}
	defer pool.Close()

	var workerReady readinessCheck
	if service == API {
		client := readinessClient(1500 * time.Millisecond)
		defer client.CloseIdleConnections()
		workerReady = func(ctx context.Context) bool {
			return httpReady(ctx, client, cfg.workerReadyURL)
		}
	}
	gin.SetMode(gin.ReleaseMode)
	queries := sqlc.New(pool)
	router := healthRouter(logger, databaseCheck(queries), workerReady)
	if service == API {
		identityCfg, err := loadIdentityConfig()
		if err != nil {
			return err
		}
		auth, err := identity.New(pool, identityCfg)
		if err != nil {
			return errors.New("failed to initialize mobile identity")
		}
		routes := router.Group("/api/v1")
		auth.Register(routes)
		publicconfig.Register(routes, identityCfg.TermsVersion, identityCfg.PrivacyVersion)
	}
	server := &http.Server{
		Handler:           router,
		ReadHeaderTimeout: 3 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      5 * time.Second,
		IdleTimeout:       30 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	listener, err := net.Listen("tcp4", listenAddress)
	if err != nil {
		return errors.New("failed to listen for HTTP")
	}
	logger.Info("HTTP server started", "address", listenAddress)
	if service == Worker {
		pruneCtx, cancel := context.WithCancel(ctx)
		defer cancel()
		go pruneIdentity(pruneCtx, queries, logger)
	}

	done := make(chan error, 1)
	go func() {
		done <- server.Serve(listener)
	}()

	select {
	case <-done:
		return errors.New("HTTP server stopped unexpectedly")
	case <-ctx.Done():
		stop()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			server.Close()
			return errors.New("HTTP server shutdown failed")
		}
		logger.Info("HTTP server stopped")
		return nil
	}
}

func pruneIdentity(ctx context.Context, queries *sqlc.Queries, logger *slog.Logger) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			probe, cancel := context.WithTimeout(ctx, time.Second)
			err := identity.Prune(probe, queries)
			cancel()
			if err != nil && ctx.Err() == nil {
				logger.Warn("identity retention cleanup failed")
			}
		}
	}
}
