// Package publicconfig serves the mobile application's public settings.
package publicconfig

import (
	"context"
	"net/http"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
)

// Register exposes the current document versions and the local stack's service status.
func Register(routes gin.IRoutes, queries *sqlc.Queries, termsVersion, privacyVersion string) {
	routes.GET("/config", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		regions, err := queries.ListEnabledRegionIDs(ctx)
		if err != nil {
			geo.WriteUnavailable(c)
			return
		}
		if regions == nil {
			regions = []pgtype.UUID{}
		}
		c.JSON(http.StatusOK, gin.H{
			"flags": gin.H{
				"reports_enabled":          false,
				"media_upload_enabled":     false,
				"support_one_time_enabled": false,
				"support_monthly_enabled":  false,
				"geocoding_enabled":        false,
			},
			"limits": gin.H{
				"case_creation_per_hour":      5,
				"list_default":                30,
				"list_max":                    100,
				"public_viewport_max_items":   500,
				"geocode_min_query_chars":     3,
				"geocode_max_query_chars":     200,
				"geocode_search_debounce_ms":  400,
				"geocode_search_max_results":  10,
				"geocode_requests_per_minute": 30,
			},
			"enabled_region_ids":  regions,
			"terms_version":       termsVersion,
			"privacy_version":     privacyVersion,
			"service_mode":        "read_only",
			"service_message_key": "service.read_only",
		})
	})
}
