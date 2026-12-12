package admin

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func (s *Service) handleAudit(c *gin.Context) {
	filters, limit, cursor, ok := parseAuditQuery(c.Request.URL.RawQuery)
	if !ok {
		writeStaffError(c, errInvalidInput)
		return
	}

	ctx := c.Request.Context()
	result, err := s.auditLog(ctx, s.credentials(c), filters, cursor, limit)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}
