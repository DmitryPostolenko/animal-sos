package cases

import (
	"net/http"
	"strings"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
	"github.com/gin-gonic/gin"
)

func (s *Handler) claimCase(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	key, ok := readCaseKey(c)
	if !ok || !emptyCaseCommand(c.Request) {
		writeCaseProblem(c, invalidInput)
		return
	}
	s.respondToAssignment(c, claimOperation, key, "")
}

func (s *Handler) releaseCase(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	raw, key, ok := readCaseCommand(c)
	var reason *string
	if !ok || c.Request.URL.RawQuery != "" || !decodeCreateObject(raw, map[string]createField{"reason": {target: &reason}}) ||
		!validPrivateText(reason, 1000) || strings.TrimSpace(*reason) == "" {
		writeCaseProblem(c, invalidInput)
		return
	}
	s.respondToAssignment(c, releaseOperation, key, strings.TrimSpace(*reason))
}

func (s *Handler) respondToAssignment(c *gin.Context, operation, key, reason string) {
	id := caseUUID(c.Param("id"))
	if !id.Valid {
		writeCaseProblem(c, invalidInput)
		return
	}
	view, err := s.changeAssignment(c.Request.Context(), identity.CredentialsFrom(c.Request), c.Request.Header.Values("If-Match"), operation, key, assignmentCommand{CaseID: id, Reason: reason})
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
