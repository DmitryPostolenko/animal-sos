package transport

import (
	"net/http"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

func (s Participation) registerBlocks(api *gin.RouterGroup) {
	api.POST("/blocks", s.blockUser)
	api.DELETE("/blocks/:user_id", s.unblockUser)
}

func (s Participation) blockUser(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	raw, key, valid := readCaseCommand(c)
	var peerID string
	if !valid || c.Request.URL.RawQuery != "" || !decodeCreateObject(raw, map[string]createField{
		"blocked_user_id": {target: &peerID},
	}) {
		writeCaseProblem(c, contract.ErrInvalid)
		return
	}
	s.handleBlock(c, command.BlockOperation, key, value.ParseID(peerID))
}

func (s Participation) unblockUser(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	key, valid := readCaseKey(c)
	if !valid || c.Request.URL.RawQuery != "" || c.Request.ContentLength != 0 {
		writeCaseProblem(c, contract.ErrInvalid)
		return
	}
	s.handleBlock(c, command.UnblockOperation, key, value.ParseID(c.Param("user_id")))
}

func (s Participation) handleBlock(c *gin.Context, operation, key string, peer value.ID) {
	if !peer.Valid {
		writeCaseProblem(c, contract.ErrInvalid)
		return
	}

	result, err := s.Block(c.Request.Context(), credentials(c), operation, key, peer)
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	if operation == command.UnblockOperation {
		c.Status(http.StatusNoContent)
		return
	}
	c.JSON(http.StatusOK, blockResponse{Blocked: result.Blocked, AffectedCases: mapItems(result.AffectedCases, presentBlockCase)})
}
