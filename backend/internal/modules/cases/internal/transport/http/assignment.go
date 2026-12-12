package transport

import (
	"net/http"
	"strings"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

func (s Coordination) claimCase(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	key, ok := readCaseKey(c)
	if !ok || !emptyCaseCommand(c.Request) {
		writeCaseProblem(c, contract.ErrInvalid)
		return
	}
	s.respondToAssignment(c, command.ClaimOperation, key, "")
}

func (s Coordination) releaseCase(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	raw, key, ok := readCaseCommand(c)
	var reason *string
	if !ok || c.Request.URL.RawQuery != "" || !decodeCreateObject(raw, map[string]createField{"reason": {target: &reason}}) ||
		!validPrivateText(reason, 1000) || strings.TrimSpace(*reason) == "" {
		writeCaseProblem(c, contract.ErrInvalid)
		return
	}
	s.respondToAssignment(c, command.ReleaseOperation, key, strings.TrimSpace(*reason))
}

func (s Coordination) respondToAssignment(c *gin.Context, operation, key, reason string) {
	id := value.ParseID(c.Param("id"))
	if !id.Valid {
		writeCaseProblem(c, contract.ErrInvalid)
		return
	}
	view, err := s.Assignment(c.Request.Context(), credentials(c), expected(c), operation, key, command.AssignmentInput{CaseID: id, Reason: reason})
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	if view == nil {
		c.Status(http.StatusNoContent)
		return
	}
	c.JSON(http.StatusOK, view)
}
