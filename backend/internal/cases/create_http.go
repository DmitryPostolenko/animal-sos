package cases

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/requestmeta"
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
	var retry *int
	if problem.retryAfter > 0 {
		retry = &problem.retryAfter
		c.Header("Retry-After", strconv.Itoa(*retry))
	}
	c.JSON(problem.status, gin.H{"error": gin.H{
		"code": problem.code, "message_key": "errors." + strings.ToLower(problem.code),
		"request_id": requestmeta.ID(c), "field_errors": []any{}, "retry_after_seconds": retry,
	}})
}
