package cases

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/http"
	"github.com/gin-gonic/gin"
)

func writeCaseProblem(c *gin.Context, err error) {
	problem := caseFailure(err)
	httpapi.Problem(c, problem.status, problem.code, problem.retryAfter)
}
