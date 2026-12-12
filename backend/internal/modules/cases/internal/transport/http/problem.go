package transport

import (
	"errors"
	"net/http"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/command"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	httpapi "github.com/DmitryPostolenko/animal-sos/backend/internal/platform/http"
	"github.com/gin-gonic/gin"
)

func credentials(c *gin.Context) identity.Credentials {
	return identity.Bearer(c.Request.Header.Values("Authorization"))
}

func expected(c *gin.Context) command.Expected {
	version, err := contract.ExpectedCaseVersion(c.Request.Header.Values("If-Match"))
	return command.Expected{Version: version, Err: err}
}

func writeCaseProblem(c *gin.Context, err error) {
	if errors.Is(err, identity.ErrRequired) {
		httpapi.Problem(c, http.StatusUnauthorized, "AUTH_REQUIRED", 0)
		return
	}
	var failure *contract.Failure
	if !errors.As(err, &failure) {
		failure = contract.ErrUnavailable
	}
	status := http.StatusConflict
	switch failure {
	case contract.ErrInvalid, contract.ErrOutsideCoverage:
		status = http.StatusBadRequest
	case contract.ErrReadOnly, contract.ErrAssignmentDenied:
		status = http.StatusForbidden
	case contract.ErrNotFound:
		status = http.StatusNotFound
	case contract.ErrVersionRequired:
		status = http.StatusPreconditionRequired
	case contract.ErrUnavailable:
		status = http.StatusServiceUnavailable
	default:
		if failure.Code == "RATE_LIMITED" {
			status = http.StatusTooManyRequests
		}
	}
	httpapi.Problem(c, status, failure.Code, failure.RetryAfter)
}
