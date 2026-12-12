package httpapi

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

// AuthFailure maps safe authentication errors for mobile, staff and deletion routes.
func AuthFailure(err error) (status int, code string, retry int) {
	var failure interface{ PublicFailure() (string, int) }
	if !errors.As(err, &failure) {
		return 0, "", 0
	}
	code, retry = failure.PublicFailure()
	switch code {
	case "VALIDATION_FAILED":
		status = http.StatusBadRequest
	case "AUTH_CHALLENGE_INVALID", "AUTH_REQUIRED", "REFRESH_INVALID":
		status = http.StatusUnauthorized
	case "DOCUMENT_VERSION_CONFLICT", "IDEMPOTENCY_KEY_REUSED":
		status = http.StatusConflict
	case "RATE_LIMITED":
		status = http.StatusTooManyRequests
	default:
		return http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE", 0
	}
	return status, code, retry
}

func WriteAuthFailure(c *gin.Context, err error) {
	status, code, retry := AuthFailure(err)
	if status == 0 {
		status, code = http.StatusServiceUnavailable, "PROVIDER_UNAVAILABLE"
	}
	Problem(c, status, code, retry)
}
