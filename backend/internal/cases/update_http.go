package cases

import (
	"context"
	"net/http"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
	"github.com/gin-gonic/gin"
)

func (s *Handler) update(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := caseUUID(c.Param("id"))
	raw, key, ok := readCaseCommand(c)
	if !id.Valid || !ok {
		writeCaseProblem(c, invalidInput)
		return
	}
	patch, ok := parseCasePatch(raw)
	if !ok {
		writeCaseProblem(c, invalidInput)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	result, err := s.patchCase(ctx, identity.CredentialsFrom(c.Request), c.Request.Header.Values("If-Match"), id, patch, key)
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}
