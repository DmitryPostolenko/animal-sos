package transport

import (
	"net/http"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/application"
	"github.com/gin-gonic/gin"
)

func (s deletionHandler) requestDeletion(target string) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()
		id := application.ParseID(c.Param("id"))
		var command deletionCommand
		if !id.Valid || c.Request.URL.RawQuery != "" ||
			!readDirectoryObject(c, 8192, []string{"confirm", "reason"}, nil, nil, &command) ||
			!command.Confirm {
			writeStaffError(c, application.ErrInvalidInput)
			return
		}
		reason, valid := application.CleanDirectoryText(command.Reason, 500)
		if !valid {
			writeStaffError(c, application.ErrInvalidInput)
			return
		}
		command.Reason = reason
		operation := "delete_account"
		if target == "case" {
			version, err := cases.ExpectedCaseVersion(c.Request.Header.Values("If-Match"))
			if err != nil {
				writeStaffCaseError(c, err)
				return
			}
			command.Version = version
			operation = "delete_case"
		}
		request, err := s.newDirectoryRequest(c, operation, id, struct {
			Reason  string
			Version int64
		}{reason, command.Version})
		if err != nil {
			writeStaffError(c, err)
			return
		}

		receipt, err := s.ops.SubmitDeletion(ctx, s.credentials(c), target, request, id, application.DeletionCommand(command))
		if err != nil {
			writeStaffCaseError(c, err)
			return
		}
		if target == "case" {
			c.Status(http.StatusNoContent)
			return
		}
		c.JSON(http.StatusAccepted, receipt)
	}
}
