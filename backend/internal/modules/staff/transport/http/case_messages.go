package transport

import (
	"net/http"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/application"
	"github.com/gin-gonic/gin"
)

func (s caseworkHandler) readStaffCaseMessages(c *gin.Context) {
	id := application.ParseID(c.Param("id"))
	request := staffCaseMessagesRequest{Limit: 30}
	if !id.Valid || c.Request.URL.RawQuery != "" ||
		!readDirectoryObject(c, 8192, []string{"reason"}, []string{"after_cursor", "limit"}, nil, &request) {
		writeStaffError(c, application.ErrInvalidInput)
		return
	}
	reason, ok := application.CleanDirectoryText(request.Reason, 500)
	if !ok || request.Limit < 1 || request.Limit > 100 {
		writeStaffError(c, application.ErrInvalidInput)
		return
	}
	afterCursor := ""
	if request.AfterCursor != nil {
		afterCursor = *request.AfterCursor
		if len(afterCursor) == 0 || len(afterCursor) > 1024 {
			writeStaffError(c, application.ErrInvalidInput)
			return
		}
	}

	ctx := c.Request.Context()
	result, err := s.ops.CaseMessages(ctx, s.credentials(c), id, reason, afterCursor, application.StaffCaseMessagesRequest(request))
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}
