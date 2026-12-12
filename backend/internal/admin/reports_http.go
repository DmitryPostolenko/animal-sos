package admin

import (
	"net/http"
	"slices"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Service) registerReports(routes *gin.RouterGroup) {
	routes.GET("/reports", s.listReports)
	routes.GET("/reports/:id", s.getReport)
	routes.POST("/reports/:id/decision", s.reportCommand("decide_report"))
	routes.POST("/reports/:id/appeal/decision", s.reportCommand("decide_appeal"))
	routes.POST("/reports/:id/reply", s.reportCommand("reply_report"))
}

func (s *Service) listReports(c *gin.Context) {
	listDirectory(s, c, "report", readReportPage, func(r reportSummary) pgtype.UUID { return r.ID })
}

func (s *Service) getReport(c *gin.Context) {
	id := readUUID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" {
		writeStaffError(c, errInvalidInput)
		return
	}
	ctx := c.Request.Context()
	out, err := s.reportDetail(ctx, s.credentials(c), id)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func readReportInput(c *gin.Context, operation string) (reportInput, bool) {
	var body reportInput
	fields := []string{"action", "reason"}
	if operation == "reply_report" {
		fields = []string{"message_key", "reason"}
	}
	if !readDirectoryObject(c, 8192, fields, nil, nil, &body) {
		return body, false
	}
	var ok bool
	body.Reason, ok = cleanDirectoryText(body.Reason, 500)
	if !ok {
		return body, false
	}
	switch operation {
	case "decide_report":
		return body, body.Action == "uphold" || body.Action == "dismiss"
	case "decide_appeal":
		return body, body.Action == "affirm" || body.Action == "reopen_review"
	default:
		return body, slices.Contains([]string{"reports.received", "reports.review_complete", "reports.action_taken", "reports.dismissed"}, body.Key)
	}
}

func (s *Service) reportCommand(operation string) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := readUUID(c.Param("id"))
		body, ok := readReportInput(c, operation)
		if !id.Valid || !ok || c.Request.URL.RawQuery != "" {
			writeStaffError(c, errInvalidInput)
			return
		}
		request, err := s.newDirectoryRequest(c, operation, id, body)
		if err != nil {
			writeStaffError(c, err)
			return
		}
		ctx := c.Request.Context()
		result, err := s.applyReportAction(ctx, s.credentials(c), id, operation, request, body)
		if err != nil {
			writeStaffError(c, err)
			return
		}
		status := http.StatusOK
		if operation == "reply_report" {
			status = http.StatusAccepted
		}
		c.JSON(status, result)
	}
}
