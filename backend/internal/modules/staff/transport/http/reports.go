package transport

import (
	"net/http"
	"slices"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/application"
	"github.com/gin-gonic/gin"
)

func (s reviewsHandler) registerReports(routes *gin.RouterGroup) {
	routes.GET("/reports", s.listReports)
	routes.GET("/reports/:id", s.getReport)
	routes.POST("/reports/:id/message/access", s.readStaffReportMessage)
	routes.POST("/reports/:id/decision", s.reportCommand("decide_report"))
	routes.POST("/reports/:id/appeal/decision", s.reportCommand("decide_appeal"))
	routes.POST("/reports/:id/reply", s.reportCommand("reply_report"))
}

func (s reviewsHandler) readStaffReportMessage(c *gin.Context) {
	var body struct {
		Reason string `json:"reason"`
	}
	id := application.ParseID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" || !readDirectoryObject(c, 8192, []string{"reason"}, nil, nil, &body) {
		writeStaffError(c, application.ErrInvalidInput)
		return
	}
	message, err := s.ops.ReportMessage(c.Request.Context(), s.credentials(c), id, body.Reason)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, reportMessageResponse(message))
}

func (s reviewsHandler) listReports(c *gin.Context) {
	result, err := s.ops.ListReports(c.Request.Context(), s.credentials(c), c.Request.URL.RawQuery)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, presentPage(result))
}

func (s reviewsHandler) getReport(c *gin.Context) {
	id := application.ParseID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" {
		writeStaffError(c, application.ErrInvalidInput)
		return
	}
	ctx := c.Request.Context()
	out, err := s.ops.ReportDetail(ctx, s.credentials(c), id)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, reportDetailResponse{
		ReportFields: out.ReportFields, Owner: out.Owner, Explanation: out.Explanation,
		Appeal: (*reportAppealResponse)(out.Appeal),
	})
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
	body.Reason, ok = application.CleanDirectoryText(body.Reason, 500)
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

func (s reviewsHandler) reportCommand(operation string) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := application.ParseID(c.Param("id"))
		body, ok := readReportInput(c, operation)
		if !id.Valid || !ok || c.Request.URL.RawQuery != "" {
			writeStaffError(c, application.ErrInvalidInput)
			return
		}
		request, err := s.newDirectoryRequest(c, operation, id, body)
		if err != nil {
			writeStaffError(c, err)
			return
		}
		ctx := c.Request.Context()
		result, err := s.ops.ApplyReportAction(ctx, s.credentials(c), id, operation, request, application.ReportInput(body))
		if err != nil {
			writeStaffError(c, err)
			return
		}
		status := http.StatusOK
		if operation == "reply_report" {
			status = http.StatusAccepted
		}
		c.JSON(status, presentReportAction(result))
	}
}
