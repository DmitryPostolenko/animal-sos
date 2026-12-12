package transport

import (
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/internal/application/command"
	httpapi "github.com/DmitryPostolenko/animal-sos/backend/internal/platform/http"
	"github.com/gin-gonic/gin"
)

func writeCaseProblem(c *gin.Context, err error) {
	var limit command.RateLimit
	switch {
	case errors.Is(err, contract.ErrInvalidCursor):
		httpapi.Problem(c, 400, "VALIDATION_FAILED", 0)
	case errors.Is(err, application.ErrMissing):
		httpapi.Problem(c, 404, "NOT_FOUND", 0)
	case errors.Is(err, application.ErrBusy):
		httpapi.Problem(c, 409, "REQUEST_IN_PROGRESS", 2)
	case errors.Is(err, application.ErrChanged):
		httpapi.Problem(c, 409, "CASE_ASSIGNMENT_CHANGED", 0)
	case errors.Is(err, command.ErrReadOnly):
		httpapi.Problem(c, 403, "SERVICE_READ_ONLY", 0)
	case errors.Is(err, command.ErrKey):
		httpapi.Problem(c, 409, "IDEMPOTENCY_KEY_REUSED", 0)
	case errors.Is(err, command.ErrClientID):
		httpapi.Problem(c, 409, "CLIENT_MESSAGE_ID_REUSED", 0)
	case errors.As(err, &limit):
		httpapi.Problem(c, 429, "RATE_LIMITED", limit.Retry)
	default:
		if status, code, retry := httpapi.AuthFailure(err); status != 0 {
			httpapi.Problem(c, status, code, retry)
			return
		}
		httpapi.Problem(c, 503, "PROVIDER_UNAVAILABLE", 0)
	}
}
