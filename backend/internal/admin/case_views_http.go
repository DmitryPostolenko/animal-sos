package admin

import (
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Service) registerCases(routes *gin.RouterGroup) {
	routes.GET("/cases", s.listCases)
	routes.GET("/cases/:id", s.caseRead("Staff case detail read", staffCaseDetail))
	routes.GET("/cases/:id/events", s.caseRead("Staff case history read", s.readStaffHistory))
	routes.GET("/cases/:id/assignment-candidates", s.caseRead("Staff assignment candidates read", s.readAssignmentCandidates))
	routes.POST("/cases/:id/messages/access", s.readStaffCaseMessages)
	for _, action := range []string{"assign", "release", "progress", "complete", "cancel", "reopen", "compare", "merge"} {
		routes.POST("/cases/:id/"+action, s.staffCaseAction(action))
	}
}

func (s *Service) listCases(c *gin.Context) {
	listDirectory(s, c, "case", readStaffCaseQueue, func(item staffQueueItem) pgtype.UUID { return item.ID })
}

func (s *Service) caseRead(reason string, read staffCaseReader) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := readUUID(c.Param("id"))
		if !id.Valid {
			writeStaffError(c, errInvalidInput)
			return
		}

		ctx := c.Request.Context()
		result, err := s.inspectCase(ctx, s.credentials(c), staffCaseQuery{raw: c.Request.URL.RawQuery, versions: c.Request.Header.Values("If-Match")}, id, read, reason)
		if err != nil {
			writeStaffCaseError(c, err)
			return
		}
		c.JSON(200, result)
	}
}
