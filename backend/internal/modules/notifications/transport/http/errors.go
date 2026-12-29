package transport

import (
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/application"
	httpapi "github.com/DmitryPostolenko/animal-sos/backend/internal/platform/http"
	"github.com/gin-gonic/gin"
)

func writeProblem(c *gin.Context, err error) {
	switch {
	case errors.Is(err, application.ErrInvalid):
		httpapi.Problem(c, 400, "VALIDATION_FAILED", 0)
	case errors.Is(err, application.ErrInstallation):
		httpapi.Problem(c, 403, "DEVICE_INSTALLATION_MISMATCH", 0)
	case errors.Is(err, application.ErrMissing):
		httpapi.Problem(c, 404, "NOT_FOUND", 0)
	case errors.Is(err, application.ErrReplied):
		httpapi.Problem(c, 409, "TRANSITION_NOT_ALLOWED", 0)
	case errors.Is(err, application.ErrBound):
		httpapi.Problem(c, 409, "DEVICE_TOKEN_BOUND", 0)
	case errors.Is(err, application.ErrBusy):
		httpapi.Problem(c, 409, "REQUEST_IN_PROGRESS", 2)
	default:
		if status, code, retry := httpapi.AuthFailure(err); status != 0 {
			httpapi.Problem(c, status, code, retry)
			return
		}
		httpapi.Problem(c, 503, "PROVIDER_UNAVAILABLE", 0)
	}
}
