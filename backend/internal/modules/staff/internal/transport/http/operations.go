package transport

import (
	"net/http"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/internal/application"
	"github.com/gin-gonic/gin"
)

func (s operationsHandler) registerOperations(routes *gin.RouterGroup) {
	routes.GET("/operator-tasks", s.listOperatorTasks)
	routes.POST("/operator-tasks/:id/resolve", s.changeQueueItem("operator_task"))
	routes.GET("/jobs", s.listJobs)
	routes.POST("/jobs/:id/requeue", s.changeQueueItem("job"))
	routes.GET("/operations", s.operations)
}

func (s operationsHandler) listOperatorTasks(c *gin.Context) {
	result, err := s.ops.ListTasks(c.Request.Context(), s.credentials(c), c.Request.URL.RawQuery)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (s operationsHandler) operations(c *gin.Context) {
	f, _, _, err := application.ParseDirectoryQuery(c.Request.URL.RawQuery, "operations")
	if err != nil {
		writeStaffError(c, err)
		return
	}
	ctx := c.Request.Context()
	summary, err := s.ops.OperationsSummary(ctx, s.credentials(c), f)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, summary)
}

func (s operationsHandler) changeQueueItem(target string) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := application.ParseID(c.Param("id"))
		var body struct {
			Reason string `json:"reason"`
		}
		if !id.Valid || c.Request.URL.RawQuery != "" || !readDirectoryObject(c, 4096, []string{"reason"}, nil, nil, &body) {
			writeStaffError(c, application.ErrInvalidInput)
			return
		}
		reason, valid := application.CleanDirectoryText(body.Reason, 500)
		if !valid {
			writeStaffError(c, application.ErrInvalidInput)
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
		result, err := s.ops.UpdateQueue(ctx, s.credentials(c), id, target, reason, request)
		if err != nil {
			writeStaffError(c, err)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}
