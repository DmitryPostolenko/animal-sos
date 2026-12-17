package transport

import (
	moderation "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/contract"
	"net/http"
	"slices"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/application"
	"github.com/gin-gonic/gin"
)

func (s moderationHandler) readModerationUser(c *gin.Context) {
	id := application.ParseID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" {
		writeStaffError(c, application.ErrInvalidInput)
		return
	}
	ctx := c.Request.Context()
	result, err := s.ops.ModerationAccountDetail(ctx, s.credentials(c), id)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, presentModerationAccount(result))
}

func (s moderationHandler) readModerationContact(c *gin.Context) {
	var command struct {
		Reason string `json:"reason"`
	}
	id := application.ParseID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" || !readDirectoryObject(c, 8192, []string{"reason"}, nil, nil, &command) {
		writeStaffError(c, application.ErrInvalidInput)
		return
	}
	reason, valid := application.CleanDirectoryText(command.Reason, 500)
	if !valid {
		writeStaffError(c, application.ErrInvalidInput)
		return
	}
	ctx := c.Request.Context()
	email, err := s.ops.ModerationContact(ctx, s.credentials(c), id, reason)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"type": "email", "value": email})
}

func (s moderationHandler) readModerationBlocks(c *gin.Context) {
	id := application.ParseID(c.Param("id"))
	filters, limit, cursor, err := application.ParseDirectoryQuery(c.Request.URL.RawQuery, "user_blocks")
	if !id.Valid || filters.RegionID.Valid || err != nil {
		writeStaffError(c, application.ErrInvalidInput)
		return
	}
	ctx := c.Request.Context()
	result, err := s.ops.ModerationBlocks(ctx, s.credentials(c), id, cursor, limit)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, presentPage(result))
}

func (s moderationHandler) changeModerationUserStatus(c *gin.Context) {
	var command changeModerationUserStatusInput
	id := application.ParseID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" ||
		!readDirectoryObject(c, 8192, []string{"status", "reason"}, nil, nil, &command) ||
		!moderation.AccountState(command.Status) {
		writeStaffError(c, application.ErrInvalidInput)
		return
	}
	reason, valid := application.CleanDirectoryText(command.Reason, 500)
	if !valid {
		writeStaffError(c, application.ErrInvalidInput)
		return
	}
	command.Reason = reason
	request, err := s.newDirectoryRequest(c, "moderate_account", id, command)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	ctx := c.Request.Context()
	result, err := s.ops.UpdateAccountStatus(ctx, s.credentials(c), id, application.ChangeModerationUserStatusInput(command), request, reason)
	if err != nil {
		writeStaffCaseError(c, err)
		return
	}
	c.JSON(http.StatusOK, presentModerationAccount(result))
}

func (s moderationHandler) warnModerationUser(c *gin.Context) {
	var command warnModerationUserInput
	id := application.ParseID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" ||
		!readDirectoryObject(c, 8192, []string{"message_key", "reason"}, nil, nil, &command) ||
		!slices.Contains([]string{"moderation.safety_warning", "moderation.privacy_warning", "moderation.conduct_warning"}, command.Key) {
		writeStaffError(c, application.ErrInvalidInput)
		return
	}
	reason, valid := application.CleanDirectoryText(command.Reason, 500)
	if !valid {
		writeStaffError(c, application.ErrInvalidInput)
		return
	}
	command.Reason = reason
	request, err := s.newDirectoryRequest(c, "warn_account", id, command)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	ctx := c.Request.Context()
	notice, at, err := s.ops.IssueWarning(ctx, s.credentials(c), id, request, application.WarnModerationUserInput(command), reason)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"id": notice, "state": "queued", "created_at": at})
}
