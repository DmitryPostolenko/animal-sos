package admin

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func (s *Service) readStaffCaseMessages(c *gin.Context) {
	id := readUUID(c.Param("id"))
	request := staffCaseMessagesRequest{Limit: 30}
	if !id.Valid || c.Request.URL.RawQuery != "" ||
		!readDirectoryObject(c, 8192, []string{"reason"}, []string{"after_cursor", "limit"}, nil, &request) {
		writeStaffError(c, errInvalidInput)
		return
	}
	reason, ok := cleanDirectoryText(request.Reason, 500)
	if !ok || request.Limit < 1 || request.Limit > 100 {
		writeStaffError(c, errInvalidInput)
		return
	}
	afterCursor := ""
	if request.AfterCursor != nil {
		afterCursor = *request.AfterCursor
		if len(afterCursor) == 0 || len(afterCursor) > 1024 {
			writeStaffError(c, errInvalidInput)
			return
		}
	}

	ctx := c.Request.Context()
	result, err := s.caseMessages(ctx, s.credentials(c), id, reason, afterCursor, request)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}
