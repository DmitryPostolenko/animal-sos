package transport

import (
	moderation "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/contract"
	"net/http"
	"slices"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/application"
	"github.com/gin-gonic/gin"
)

func (s moderationHandler) listMediaForReview(c *gin.Context) {
	result, err := s.ops.ListMedia(c.Request.Context(), s.credentials(c), c.Request.URL.RawQuery)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, presentPage(result))
}

func (s moderationHandler) decideMedia(c *gin.Context) {
	var command decideMediaInput
	id := application.ParseID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" ||
		!readDirectoryObject(c, 8192, []string{"moderation_state", "sensitivity", "reason"}, nil, nil, &command) ||
		!moderation.MediaDecision(command.Moderation, command.Sensitivity) {
		writeStaffError(c, application.ErrInvalidInput)
		return
	}
	reason, valid := application.CleanDirectoryText(command.Reason, 500)
	if !valid {
		writeStaffError(c, application.ErrInvalidInput)
		return
	}
	command.Reason = reason
	request, err := s.newDirectoryRequest(c, "moderate_media", id, command)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	ctx := c.Request.Context()
	result, err := s.ops.ReviewMedia(ctx, s.credentials(c), id, request, application.DecideMediaInput(command), reason)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (s moderationHandler) moderateMessage(c *gin.Context) {
	var command moderateMessageInput
	id := application.ParseID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" ||
		!readDirectoryObject(c, 8192, []string{"action", "reason"}, nil, nil, &command) ||
		!slices.Contains([]string{"hide", "remove", "restore"}, command.Action) {
		writeStaffError(c, application.ErrInvalidInput)
		return
	}
	reason, valid := application.CleanDirectoryText(command.Reason, 500)
	if !valid {
		writeStaffError(c, application.ErrInvalidInput)
		return
	}
	command.Reason = reason
	request, err := s.newDirectoryRequest(c, "moderate_message", id, command)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	ctx := c.Request.Context()
	result, err := s.ops.ReviewMessage(ctx, s.credentials(c), id, request, application.ModerateMessageInput(command), reason)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, moderateMessageResponse(result))
}
