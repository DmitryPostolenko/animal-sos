package platform

import (
	"context"
	"errors"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/deletion"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/media"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/moderation"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/notifications"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/publicconfig"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/responders"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Service string

const (
	API         Service = "api"
	Worker      Service = "worker"
	MediaWorker Service = "media-worker"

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
	case service == Worker && len(os.Args) == 2 && (os.Args[1] == "replay-deletion-journal" || os.Args[1] == "seal-deletion-journal"):
		if err := runJournalRecovery(os.Args[1]); err != nil {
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
	if os.Getenv("DELETION_RECOVERY_MODE") == "true" {
		return errors.New("serving is disabled during journal recovery")
	}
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
	// Bound request concurrency at the database. Never raise a lower DSN limit.
	if cfg.apiPoolCap > 0 && poolConfig.MaxConns > cfg.apiPoolCap {
		if poolConfig.MinConns > cfg.apiPoolCap || poolConfig.MinIdleConns > cfg.apiPoolCap {
			return errors.New("API_DB_POOL_CAP is below the configured database minimum")
		}
		poolConfig.MaxConns = cfg.apiPoolCap
	}
	poolConfig.ConnConfig.ConnectTimeout = time.Second
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return errors.New("failed to initialize database pool")
	}
	defer pool.Close()
	var erasure *deletion.Service
	if service == API || service == Worker {
		journal, err := openDeletionJournal()
		if err != nil {
			return err
		}
		erasure = deletion.New(pool, journal)
	}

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
	if err := router.SetTrustedProxies(cfg.trustedProxyIPs); err != nil {
		return errors.New("failed to configure trusted proxy addresses")
	}
	var mediaStore media.ObjectStore
	if service == API || service == MediaWorker {
		mediaStore, err = loadMediaStorage(cfg.mediaMode)
		if err != nil {
			return err
		}
	}

	var deviceCodec *notifications.DeviceTokenCodec
	var deviceKey [32]byte
	var pushProvider notifications.PushProvider
	pushEnabled := service == Worker && cfg.deliveryEnabled && cfg.pushMode != "off"
	if service == API || pushEnabled {
		deviceKey, err = readIdentityKey("PUSH_DEVICE_KEY")
		if err != nil {
			return err
		}
		deviceCodec, err = notifications.NewDeviceTokenCodec(deviceKey)
		if err != nil {
			return errors.New("failed to initialize device token storage")
		}
	}
	if pushEnabled {
		pushProvider, err = notifications.NewPushProvider(ctx, cfg.pushMode, cfg.fcmProject)
		if err != nil {
			return errors.New("failed to initialize configured push provider")
		}
	}
	if service == API {
		identityCfg, err := loadIdentityConfig()
		if err != nil {
			return err
		}
		identityCfg.Mailer = cfg.mailer
		auth, err := identity.New(pool, identityCfg)
		if err != nil {
			return errors.New("failed to initialize mobile identity")
		}
		routes := router.Group("/api/v1")
		auth.Register(routes)
		staffKey, err := readIdentityKey("STAFF_AUTH_KEY")
		if err != nil {
			return err
		}
		if staffKey == identityCfg.OTPKey || staffKey == identityCfg.ReplayKey {
			return errors.New("staff auth key must be distinct")
		}
		origin := os.Getenv("STAFF_ADMIN_ORIGIN")
		if !validStaffOrigin(origin) || (cfg.environment != "dev" && !strings.HasPrefix(origin, "https://")) {
			return errors.New("STAFF_ADMIN_ORIGIN must be a valid admin origin")
		}
		staff, err := admin.New(pool, auth, origin, staffKey)
		if err != nil {
			return errors.New("failed to initialize staff identity")
		}
		staff.Register(routes, mediaStore, erasure)
		erasure.Register(routes, auth)
		geo.New(pool, auth.RequireActiveAccount, staffKey, nil).Register(routes)
		caseKey, err := readIdentityKey("CASE_CREATE_KEY")
		if err != nil {
			return err
		}
		if caseKey == identityCfg.OTPKey || caseKey == identityCfg.ReplayKey || caseKey == staffKey {
			return errors.New("case creation key must be distinct")
		}
		if deviceKey == caseKey || deviceKey == staffKey || deviceKey == identityCfg.OTPKey || deviceKey == identityCfg.ReplayKey {
			return errors.New("device token key must be distinct")
		}
		ugcRules, err := readIdentityVersion("CASE_UGC_RULES_VERSION")
		if err != nil {
			return err
		}
		responders.Register(routes, pool, auth, caseKey)
		moderation.Register(routes, pool, auth, caseKey)
		if err := cases.Register(routes, pool, auth, cases.Config{
			ReportsEnabled: cfg.reportsEnabled, TermsVersion: identityCfg.TermsVersion,
			PrivacyVersion: identityCfg.PrivacyVersion, UGCRulesVersion: ugcRules, CreateKey: caseKey, DeviceTokens: deviceCodec,
		}); err != nil {
			return err
		}
		if mediaStore != nil {
			mediaKey, err := readIdentityKey("MEDIA_REQUEST_KEY")
			if err != nil {
				return err
			}
			if mediaKey == caseKey || mediaKey == staffKey || mediaKey == identityCfg.OTPKey || mediaKey == identityCfg.ReplayKey || mediaKey == deviceKey {
				return errors.New("media request key must be distinct")
			}
			media.Register(routes, pool, auth, mediaStore, mediaKey, cfg.reportsEnabled)
		}
		publicconfig.Register(routes, queries, identityCfg.TermsVersion, identityCfg.PrivacyVersion, ugcRules, cfg.reportsEnabled, mediaStore != nil)
	}
	server := &http.Server{
		// The default transport logger includes remote addresses and raw panic values.
		ErrorLog:          log.New(io.Discard, "", 0),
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
	logger.Info("HTTP server started", "address", listenAddress, "environment", cfg.environment)
	go reportMetrics(ctx, service, pool, logger)
	if service == Worker {
		pruneCtx, cancel := context.WithCancel(ctx)
		defer cancel()
		go pruneExpiredRequests(pruneCtx, pool, queries, logger)
		go runDeletionWorker(pruneCtx, erasure, cfg.deletionEnabled, logger)
		if cfg.deliveryEnabled {
			go notifications.RunWorkerWithThresholds(pruneCtx, pool, logger, cfg.responseThresholds)
			if pushProvider != nil {
				go notifications.RunPushWorker(pruneCtx, pool, logger, deviceCodec, pushProvider)
			}
		}
	}

	if service == MediaWorker {
		go media.RunWorker(ctx, pool, logger, mediaStore, media.NewVipsProcessor())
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

func validStaffOrigin(value string) bool {
	origin, err := url.Parse(value)
	if err != nil || origin.Hostname() == "" || origin.User != nil || origin.Opaque != "" ||
		origin.Path != "" || origin.RawQuery != "" || origin.ForceQuery || origin.Fragment != "" || origin.String() != value {
		return false
	}
	return origin.Scheme == "https" || (origin.Scheme == "http" && origin.Hostname() == "localhost")
}

func pruneExpiredRequests(ctx context.Context, pool *pgxpool.Pool, queries *sqlc.Queries, logger *slog.Logger) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			probe, cancel := context.WithTimeout(ctx, time.Second)
			err := errors.Join(identity.Prune(probe, queries), admin.Prune(probe, pool), moderation.Prune(probe, pool), queries.PruneGeocodingLimits(probe), queries.PruneCaseRequestKeys(probe), queries.PruneResponderRequestKeys(probe), queries.PruneCaseLifecycleRequests(probe), queries.PruneBlockRequests(probe), queries.ExpirePushBindings(probe, nil))
			cancel()
			if err != nil && ctx.Err() == nil {
				logger.Warn("credential and request retention cleanup failed")
			}
		}
	}
}
