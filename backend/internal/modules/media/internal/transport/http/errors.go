package transport

import (
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/application"
	httpapi "github.com/DmitryPostolenko/animal-sos/backend/internal/platform/http"
	"github.com/gin-gonic/gin"
)

func fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, application.ErrBusy):
		httpapi.Problem(c, 409, "REQUEST_IN_PROGRESS", 2)
	case errors.Is(err, application.ErrInvalid):
		httpapi.Problem(c, 400, "VALIDATION_FAILED", 0)
	case errors.Is(err, application.ErrMissing):
		httpapi.Problem(c, 404, "NOT_FOUND", 0)
	case errors.Is(err, application.ErrReadOnly):
		httpapi.Problem(c, 403, "SERVICE_READ_ONLY", 0)
	case errors.Is(err, application.ErrExpired):
		httpapi.Problem(c, 409, "UPLOAD_EXPIRED", 0)
	case errors.Is(err, application.ErrQuota):
		httpapi.Problem(c, 409, "MEDIA_QUOTA_EXCEEDED", 0)
	case errors.Is(err, application.ErrReused):
		httpapi.Problem(c, 409, "IDEMPOTENCY_KEY_REUSED", 0)
	case errors.Is(err, application.ErrUnavailableObject):
		httpapi.Problem(c, 409, "UPLOAD_INCOMPLETE", 0)
	case errors.Is(err, application.ErrSlowDown):
		httpapi.Problem(c, 429, "RATE_LIMITED", 60)
	case errors.Is(err, application.ErrMediaNotReady):
		httpapi.Problem(c, 409, "MEDIA_NOT_READY", 0)
	case errors.Is(err, application.ErrWarningRequired):
		httpapi.Problem(c, 403, "ACCESS_DENIED", 0)
	case errors.Is(err, application.ErrConflictingGrant):
		httpapi.Problem(c, 409, "REQUEST_IN_PROGRESS", 1)
	default:
		if status, code, retry := httpapi.AuthFailure(err); status != 0 {
			httpapi.Problem(c, status, code, retry)
			return
		}
		httpapi.Problem(c, 503, "PROVIDER_UNAVAILABLE", 0)
	}
}
