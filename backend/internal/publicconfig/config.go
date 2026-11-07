// Package publicconfig serves the mobile application's public settings.
package publicconfig

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Register exposes the current document versions and the local stack's service status.
func Register(routes gin.IRoutes, termsVersion, privacyVersion string) {
	routes.GET("/config", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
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
			"enabled_region_ids":  []string{},
			"terms_version":       termsVersion,
			"privacy_version":     privacyVersion,
			"service_mode":        "read_only",
			"service_message_key": "service.read_only",
		})
	})
}
