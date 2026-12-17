package transport

import (
	"net/http"
	"slices"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/application"
	"github.com/gin-gonic/gin"
)

func (s moderationHandler) registerModeration(routes *gin.RouterGroup) {
	routes.POST("/cases/:id/moderation", s.moderateCase)
	routes.POST("/messages/:id/moderation", s.moderateMessage)
	routes.GET("/media", s.listMediaForReview)
	routes.POST("/media/:id/decision", s.decideMedia)
	routes.GET("/users/:id", s.readModerationUser)
	routes.GET("/users/:id/blocks", s.readModerationBlocks)
	routes.POST("/users/:id/contact", s.readModerationContact)
	routes.POST("/users/:id/status", s.changeModerationUserStatus)
	routes.POST("/users/:id/warn", s.warnModerationUser)
}

func (s moderationHandler) moderateCase(c *gin.Context) {
	id := application.ParseID(c.Param("id"))
	var command moderateCaseInput
	if !id.Valid || c.Request.URL.RawQuery != "" ||
		!readDirectoryObject(c, 8192, []string{"action", "reason"}, nil, nil, &command) ||
		!slices.Contains([]string{"hide", "restrict", "restore"}, command.Action) {
		writeStaffError(c, application.ErrInvalidInput)
		return
	}
	reason, valid := application.CleanDirectoryText(command.Reason, 500)
	if !valid || command.Version != 0 {
		writeStaffError(c, application.ErrInvalidInput)
		return
	}
	command.Reason = reason
	version, err := cases.ExpectedCaseVersion(c.Request.Header.Values("If-Match"))
	if err != nil {
		writeStaffCaseError(c, err)
		return
	}
	command.Version = version
	request, err := s.newDirectoryRequest(c, "moderate_case", id, command)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	ctx := c.Request.Context()
	result, err := s.ops.ApplyVisibility(ctx, s.credentials(c), id, request, version, application.ModerateCaseInput(command), reason)
	if err != nil {
		writeStaffCaseError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}
