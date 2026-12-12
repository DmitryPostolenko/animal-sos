package admin

import (
	"net/http"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/deletion"
	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/gin-gonic/gin"
)

func (s *Service) requestDeletion(service *deletion.Service, target string) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()
		id := readUUID(c.Param("id"))
		var command deletionCommand
		if !id.Valid || c.Request.URL.RawQuery != "" ||
			!readDirectoryObject(c, 8192, []string{"confirm", "reason"}, nil, nil, &command) ||
			!command.Confirm {
			writeStaffError(c, errInvalidInput)
			return
		}
		reason, valid := cleanDirectoryText(command.Reason, 500)
		if !valid {
			writeStaffError(c, errInvalidInput)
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

		receipt, err := s.submitDeletion(ctx, s.credentials(c), target, request, id, command, reason, service)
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
