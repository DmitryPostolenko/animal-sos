package admin

import (
	"net/http"
	"slices"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Service) listMediaForReview(c *gin.Context) {
	listDirectory(s, c, "media", readMediaReviewPage, func(item staffMediaReviewItem) pgtype.UUID { return item.ID })
}

func (s *Service) decideMedia(c *gin.Context) {
	var command decideMediaInput
	id := readUUID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" ||
		!readDirectoryObject(c, 8192, []string{"moderation_state", "sensitivity", "reason"}, nil, nil, &command) ||
		!slices.Contains([]string{"allowed_restricted", "blocked"}, command.Moderation) ||
		!slices.Contains([]string{"unknown", "non_graphic", "sensitive", "extreme", "prohibited"}, command.Sensitivity) ||
		(command.Moderation == "allowed_restricted" && command.Sensitivity == "prohibited") {
		writeStaffError(c, errInvalidInput)
		return
	}
	reason, valid := cleanDirectoryText(command.Reason, 500)
	if !valid {
		writeStaffError(c, errInvalidInput)
		return
	}
	command.Reason = reason
	request, err := s.newDirectoryRequest(c, "moderate_media", id, command)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	ctx := c.Request.Context()
	result, err := s.reviewMedia(ctx, s.credentials(c), id, request, command, reason)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (s *Service) moderateMessage(c *gin.Context) {
	var command moderateMessageInput
	id := readUUID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" ||
		!readDirectoryObject(c, 8192, []string{"action", "reason"}, nil, nil, &command) ||
		!slices.Contains([]string{"hide", "remove", "restore"}, command.Action) {
		writeStaffError(c, errInvalidInput)
		return
	}
	reason, valid := cleanDirectoryText(command.Reason, 500)
	if !valid {
		writeStaffError(c, errInvalidInput)
		return
	}
	command.Reason = reason
	request, err := s.newDirectoryRequest(c, "moderate_message", id, command)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	ctx := c.Request.Context()
	result, err := s.reviewMessage(ctx, s.credentials(c), id, request, command, reason)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}
