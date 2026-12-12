package cases

import (
	"context"
	"net/http"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
	"github.com/gin-gonic/gin"
)

func (s *Handler) readRequest(c *gin.Context, requiredAuth bool, read authorizedRead) {
	c.Header("Cache-Control", "private, no-store")
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	result, err := s.readAuthorized(ctx, identity.CredentialsFrom(c.Request), requiredAuth, read)
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}
