package transport

import (
	"net/http"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

func (s Editor) update(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := value.ParseID(c.Param("id"))
	raw, key, ok := readCaseCommand(c)
	if !id.Valid || !ok {
		writeCaseProblem(c, contract.ErrInvalid)
		return
	}
	patch, ok := parseCasePatch(raw)
	if !ok {
		writeCaseProblem(c, contract.ErrInvalid)
		return
	}

	result, err := s.Edit(c.Request.Context(), credentials(c), expected(c), id, patch, key)
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	c.JSON(http.StatusOK, presentParticipant(result))
}
