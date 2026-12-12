package admin

import (
	"net/http"
	"slices"

	"github.com/gin-gonic/gin"
)

func (s *Service) readModerationUser(c *gin.Context) {
	id := readUUID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" {
		writeStaffError(c, errInvalidInput)
		return
	}
	ctx := c.Request.Context()
	result, err := s.moderationAccountDetail(ctx, s.credentials(c), id)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (s *Service) readModerationContact(c *gin.Context) {
	var command struct {
		Reason string `json:"reason"`
	}
	id := readUUID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" || !readDirectoryObject(c, 8192, []string{"reason"}, nil, nil, &command) {
		writeStaffError(c, errInvalidInput)
		return
	}
	reason, valid := cleanDirectoryText(command.Reason, 500)
	if !valid {
		writeStaffError(c, errInvalidInput)
		return
	}
	ctx := c.Request.Context()
	email, err := s.moderationContact(ctx, s.credentials(c), id, reason)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"type": "email", "value": email})
}

func (s *Service) readModerationBlocks(c *gin.Context) {
	id := readUUID(c.Param("id"))
	filters, limit, cursor, err := parseDirectoryQuery(c.Request.URL.RawQuery, "user_blocks")
	if !id.Valid || filters.RegionID.Valid || err != nil {
		writeStaffError(c, errInvalidInput)
		return
	}
	ctx := c.Request.Context()
	result, err := s.moderationBlocks(ctx, s.credentials(c), id, cursor, limit)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (s *Service) changeModerationUserStatus(c *gin.Context) {
	var command changeModerationUserStatusInput
	id := readUUID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" ||
		!readDirectoryObject(c, 8192, []string{"status", "reason"}, nil, nil, &command) ||
		(command.Status != "active" && command.Status != "suspended") {
		writeStaffError(c, errInvalidInput)
		return
	}
	reason, valid := cleanDirectoryText(command.Reason, 500)
	if !valid {
		writeStaffError(c, errInvalidInput)
		return
	}
	command.Reason = reason
	request, err := s.newDirectoryRequest(c, "moderate_account", id, command)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	ctx := c.Request.Context()
	result, err := s.updateAccountStatus(ctx, s.credentials(c), id, command, request, reason)
	if err != nil {
		writeStaffCaseError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (s *Service) warnModerationUser(c *gin.Context) {
	var command warnModerationUserInput
	id := readUUID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" ||
		!readDirectoryObject(c, 8192, []string{"message_key", "reason"}, nil, nil, &command) ||
		!slices.Contains([]string{"moderation.safety_warning", "moderation.privacy_warning", "moderation.conduct_warning"}, command.Key) {
		writeStaffError(c, errInvalidInput)
		return
	}
	reason, valid := cleanDirectoryText(command.Reason, 500)
	if !valid {
		writeStaffError(c, errInvalidInput)
		return
	}
	command.Reason = reason
	request, err := s.newDirectoryRequest(c, "warn_account", id, command)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	ctx := c.Request.Context()
	notice, at, err := s.issueWarning(ctx, s.credentials(c), id, request, command, reason)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"id": notice, "state": "queued", "created_at": at})
}
