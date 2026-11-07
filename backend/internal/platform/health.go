package platform

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/gin-gonic/gin"
)

const (
	ready       = "ready"
	unavailable = "unavailable"
)

type readinessCheck func(context.Context) bool

type readinessResponse struct {
	Status   string `json:"status"`
	Database string `json:"database"`
	Worker   string `json:"worker,omitempty"`
}

func healthRouter(logger *slog.Logger, databaseReady, workerReady readinessCheck) *gin.Engine {
	router := gin.New()
	_ = router.SetTrustedProxies(nil)
	router.Use(gin.CustomRecoveryWithWriter(nil, func(c *gin.Context, _ any) {
		logger.Error("request handler panicked")
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"status": unavailable})
	}))

	router.GET("/healthz", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	router.GET("/readyz", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		ctx := c.Request.Context()
		response := readinessResponse{
			Status:   ready,
			Database: readinessStatus(databaseReady(ctx)),
		}
		if workerReady != nil {
			response.Worker = readinessStatus(workerReady(ctx))
		}

		code := http.StatusOK
		if response.Database == unavailable || response.Worker == unavailable {
			code = http.StatusServiceUnavailable
			response.Status = unavailable
		}
		c.JSON(code, response)
	})
	return router
}

func readinessStatus(ok bool) string {
	if ok {
		return ready
	}
	return unavailable
}

func databaseCheck(queries *sqlc.Queries) readinessCheck {
	return func(ctx context.Context) bool {
		ctx, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		result, err := queries.CheckReadiness(ctx)
		return err == nil && result.PostgisVersion != "" && result.SchemaReady
	}
}

func readinessClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout:   timeout,
		Transport: &http.Transport{IdleConnTimeout: 30 * time.Second},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func httpReady(ctx context.Context, client *http.Client, endpoint string) bool {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return false
	}
	response, err := client.Do(request)
	if err != nil {
		return false
	}
	defer response.Body.Close()
	// Drain small probe responses so the connection can be reused.
	_, err = io.Copy(io.Discard, io.LimitReader(response.Body, 1024))
	return err == nil && response.StatusCode == http.StatusOK
}
