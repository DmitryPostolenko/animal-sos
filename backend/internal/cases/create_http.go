package cases

import (
	"context"
	"net/http"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/http"
	"github.com/gin-gonic/gin"
)

func (s *Handler) create(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	command, key, valid := readCreate(c)
	if !valid {
		writeCaseProblem(c, invalidInput)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()

	result, err := s.publish(ctx, identity.CredentialsFrom(c.Request), command, key)
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	c.JSON(http.StatusCreated, result)
}

func writeCaseProblem(c *gin.Context, err error) {
	problem := caseFailure(err)
	httpapi.Problem(c, problem.status, problem.code, problem.retryAfter)
}
