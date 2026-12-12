package admin

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Service) registerOperations(routes *gin.RouterGroup) {
	routes.GET("/operator-tasks", s.listOperatorTasks)
	routes.POST("/operator-tasks/:id/resolve", s.changeQueueItem("operator_task"))
	routes.GET("/jobs", s.listJobs)
	routes.POST("/jobs/:id/requeue", s.changeQueueItem("job"))
	routes.GET("/operations", s.operations)
}

func (s *Service) listOperatorTasks(c *gin.Context) {
	listDirectory(s, c, "operator_task", readTaskPage, func(t operatorTask) pgtype.UUID { return t.ID })
}

func (s *Service) operations(c *gin.Context) {
	f, _, _, err := parseDirectoryQuery(c.Request.URL.RawQuery, "operations")
	if err != nil {
		writeStaffError(c, err)
		return
	}
	ctx := c.Request.Context()
	summary, err := s.operationsSummary(ctx, s.credentials(c), f)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, summary)
}

func (s *Service) changeQueueItem(target string) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := readUUID(c.Param("id"))
		var body struct {
			Reason string `json:"reason"`
		}
		if !id.Valid || c.Request.URL.RawQuery != "" || !readDirectoryObject(c, 4096, []string{"reason"}, nil, nil, &body) {
			writeStaffError(c, errInvalidInput)
			return
		}
		reason, valid := cleanDirectoryText(body.Reason, 500)
		if !valid {
			writeStaffError(c, errInvalidInput)
			return
		}
		operation := "resolve_task"
		if target == "job" {
			operation = "requeue_job"
		}
		request, err := s.newDirectoryRequest(c, operation, id, reason)
		if err != nil {
			writeStaffError(c, err)
			return
		}
		ctx := c.Request.Context()
		result, err := s.updateQueue(ctx, s.credentials(c), id, target, reason, request)
		if err != nil {
			writeStaffError(c, err)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}
