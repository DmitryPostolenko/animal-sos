package transport

import (
	"context"
	"net/http"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/publicconfig/internal/application/query"
	httpapi "github.com/DmitryPostolenko/animal-sos/backend/internal/platform/http"
	"github.com/gin-gonic/gin"
)

func Register(routes gin.IRoutes, load func(context.Context) (query.Settings, error)) {
	routes.GET("/config", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		settings, err := load(ctx)
		if err != nil {
			httpapi.Problem(c, http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE", 0)
			return
		}
		c.JSON(http.StatusOK, settings)
	})
}
