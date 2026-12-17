package transport

import (
	"net/http"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/gin-gonic/gin"
)

func (s Editor) create(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	cmd, key, valid := readCreate(c)
	if !valid {
		writeCaseProblem(c, contract.ErrInvalid)
		return
	}

	result, err := s.Publish(c.Request.Context(), credentials(c), cmd, key)
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	c.JSON(http.StatusCreated, presentParticipant(result))
}
