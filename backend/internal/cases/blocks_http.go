package cases

import (
	"context"
	"net/http"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Handler) RegisterBlocks(api *gin.RouterGroup) {
	api.POST("/blocks", s.blockUser)
	api.DELETE("/blocks/:user_id", s.unblockUser)
}

func (s *Handler) blockUser(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	raw, key, valid := readCaseCommand(c)
	var peerID string
	if !valid || c.Request.URL.RawQuery != "" || !decodeCreateObject(raw, map[string]createField{
		"blocked_user_id": {target: &peerID},
	}) {
		writeCaseProblem(c, invalidInput)
		return
	}
	s.handleBlock(c, blockOperation, key, caseUUID(peerID))
}

func (s *Handler) unblockUser(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	key, valid := readCaseKey(c)
	if !valid || c.Request.URL.RawQuery != "" || c.Request.ContentLength != 0 {
		writeCaseProblem(c, invalidInput)
		return
	}
	s.handleBlock(c, unblockOperation, key, caseUUID(c.Param("user_id")))
}

func (s *Handler) handleBlock(c *gin.Context, operation, key string, peer pgtype.UUID) {
	if !peer.Valid {
		writeCaseProblem(c, invalidInput)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	result, err := s.changeBlock(ctx, identity.CredentialsFrom(c.Request), operation, key, peer)
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	if operation == unblockOperation {
		c.Status(http.StatusNoContent)
		return
	}
	c.JSON(http.StatusOK, result)
}
