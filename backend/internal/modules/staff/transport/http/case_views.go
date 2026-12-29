package transport

import (
	"net/http"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/application"
	"github.com/gin-gonic/gin"
)

func (s caseworkHandler) registerCases(routes *gin.RouterGroup) {
	routes.GET("/cases", s.listCases)
	routes.GET("/cases/:id", caseRead(s, "Staff case detail read", application.StaffCaseDetail, unchangedCaseDetail))
	routes.GET("/cases/:id/outreach", caseRead(s, "Review current stalled case replies", application.ReadOutreach, presentOutreach))
	routes.POST("/cases/:id/remind", s.postOutreach(false))
	routes.POST("/cases/:id/contact", s.postOutreach(true))
	routes.GET("/cases/:id/events", caseRead(s, "Staff case history read", s.ops.ReadStaffHistory, presentStaffHistory))
	routes.GET("/cases/:id/assignment-candidates", caseRead(s, "Staff assignment candidates read", s.ops.ReadAssignmentCandidates, presentPage))
	routes.POST("/cases/:id/messages/access", s.readStaffCaseMessages)
	routes.POST("/cases/:id/assign", s.staffCaseAction("assign"))
	routes.POST("/cases/:id/release", s.staffCaseAction("release"))
	routes.POST("/cases/:id/progress", s.staffCaseAction("progress"))
	routes.POST("/cases/:id/complete", s.staffCaseAction("complete"))
	routes.POST("/cases/:id/cancel", s.staffCaseAction("cancel"))
	routes.POST("/cases/:id/reopen", s.staffCaseAction("reopen"))
	routes.POST("/cases/:id/compare", s.staffCaseAction("compare"))
	routes.POST("/cases/:id/merge", s.staffCaseAction("merge"))
}

func (s caseworkHandler) listCases(c *gin.Context) {
	result, err := s.ops.ListCases(c.Request.Context(), s.credentials(c), c.Request.URL.RawQuery)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, presentPage(result))
}

func caseRead[T, U any](s caseworkHandler, reason string, read application.CaseReader[T], present func(T) U) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := application.ParseID(c.Param("id"))
		if !id.Valid {
			writeStaffError(c, application.ErrInvalidInput)
			return
		}

		ctx := c.Request.Context()
		result, err := application.InspectCase(ctx, s.ops, s.credentials(c), application.CaseQuery{Raw: c.Request.URL.RawQuery, Versions: c.Request.Header.Values("If-Match")}, id, read, reason)
		if err != nil {
			writeStaffCaseError(c, err)
			return
		}
		c.JSON(200, present(result))
	}
}
