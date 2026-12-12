// Package publicconfig serves the mobile application's public settings.
package publicconfig

import (
	"context"
	"net/http"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo"
	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/publicconfig/internal/application"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
)

// Register exposes the current document versions and the local stack's service status.
func Register(routes gin.IRoutes, queries application.Regions[pgtype.UUID], termsVersion, privacyVersion, ugcRulesVersion string, allowReports, allowMedia bool) {
	routes.GET("/config", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		regions, status, err := application.Load(ctx, queries, allowReports, allowMedia)
		if err != nil {
			geo.WriteUnavailable(c)
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"flags": gin.H{
				"reports_enabled":          status.Reports,
				"media_upload_enabled":     status.Media,
				"support_one_time_enabled": false,
				"support_monthly_enabled":  false,
				"geocoding_enabled":        false,
			},
			"limits": gin.H{
				"case_creation_per_hour":      cases.PublicationLimit,
				"list_default":                cases.DefaultPageSize,
				"list_max":                    cases.MaxPageSize,
				"public_viewport_max_items":   cases.PublicViewportMaxItems,
				"geocode_min_query_chars":     3,
				"geocode_max_query_chars":     200,
				"geocode_search_debounce_ms":  400,
				"geocode_search_max_results":  10,
				"geocode_requests_per_minute": 30,
			},
			"enabled_region_ids":  regions,
			"terms_version":       termsVersion,
			"privacy_version":     privacyVersion,
			"service_mode":        status.Mode,
			"service_message_key": status.MessageKey,
			"ugc_rules_version":   ugcRulesVersion,
		})
	})
}
