package transport

import (
	"net/http"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/application"
	"github.com/gin-gonic/gin"
)

func (s grantsHandler) handleAudit(c *gin.Context) {
	filters, limit, cursor, ok := application.ParseAuditQuery(c.Request.URL.RawQuery)
	if !ok {
		writeStaffError(c, application.ErrInvalidInput)
		return
	}

	ctx := c.Request.Context()
	result, err := s.ops.AuditLog(ctx, s.credentials(c), filters, cursor, limit)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, pageResponse[auditEventResponse]{Items: mapItems(result.Items, presentAudit), NextCursor: result.NextCursor})
}
