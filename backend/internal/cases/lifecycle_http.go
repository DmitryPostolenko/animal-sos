package cases

import (
	"net/http"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
	"github.com/gin-gonic/gin"
)

func (s *Handler) registerLifecycle(api *gin.RouterGroup) {
	api.POST("/cases/:id/progress", s.handleLifecycle(progressCommand))
	api.POST("/cases/:id/complete", s.handleLifecycle(completeCommand))
	api.POST("/cases/:id/cancel", s.handleLifecycle(cancelCommand))
	api.POST("/cases/:id/reopen-request", s.handleLifecycle(reopenRequestCommand))
}

func (s *Handler) handleLifecycle(operation string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		raw, key, ok := readCaseCommand(c)
		id := caseUUID(c.Param("id"))
		if !ok || !id.Valid || c.Request.URL.RawQuery != "" {
			writeCaseProblem(c, invalidInput)
			return
		}
		command, valid := parseLifecycleCommand(raw, operation)
		if !valid {
			writeCaseProblem(c, invalidInput)
			return
		}
		command.CaseID = id
		view, err := s.changeLifecycle(c.Request.Context(), identity.CredentialsFrom(c.Request), c.Request.Header.Values("If-Match"), operation, key, command)
		if err != nil {
			writeCaseProblem(c, err)
			return
		}
		if _, isReceipt := view.(caseReviewReceipt); isReceipt {
			c.JSON(http.StatusAccepted, view)
			return
		}
		c.JSON(http.StatusOK, view)
	}
}
