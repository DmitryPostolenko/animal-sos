// Package httpapi renders the shared public HTTP error contract.
package httpapi

import (
	"strconv"
	"strings"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/requestmeta"
	"github.com/gin-gonic/gin"
)

// Problem accepts only the public error code, never a raw error or user input.
func Problem(c *gin.Context, status int, code string, retrySeconds int) {
	var retry *int
	if retrySeconds > 0 {
		retry = &retrySeconds
		c.Header("Retry-After", strconv.Itoa(retrySeconds))
	}
	c.JSON(status, gin.H{"error": gin.H{
		"code": code, "message_key": "errors." + strings.ToLower(code),
		"request_id": requestmeta.ID(c), "field_errors": []any{}, "retry_after_seconds": retry,
	}})
}
