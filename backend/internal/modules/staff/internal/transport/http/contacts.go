package transport

import (
	"cmp"
	"net/http"
	"slices"

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/internal/application"
	"github.com/gin-gonic/gin"
)

func (s directoryHandler) listContacts(c *gin.Context) {
	result, err := s.ops.ListContacts(c.Request.Context(), s.credentials(c), c.Request.URL.RawQuery)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func readContactCommand(c *gin.Context, operation string) (application.ContactCommand, bool) {
	var command application.ContactCommand
	details := []string{"category", "capabilities", "organization_name", "name", "phone", "url", "hours", "verified_at", "expires_at"}
	nullable := []string{"organization_name", "name", "phone", "url"}
	required, optional := []string{"reason"}, details
	switch operation {
	case "create_contact":
		required, optional = append(append(required, "region_id"), details...), nil
	case "remove_contact":
		required, optional = append(required, "confirm"), nil
	}
	if !readDirectoryObject(c, 8192, required, optional, nullable, &command) {
		return command, false
	}
	var valid bool
	command.Reason, valid = application.CleanDirectoryText(command.Reason, 500)
	if !valid {
		return command, false
	}
	if operation == "create_contact" {
		regionID := application.ParseID(command.RegionID)
		if !regionID.Valid {
			return command, false
		}
		command.RegionID = regionID.String()
	} else {
		command.ID = application.ParseID(c.Param("id"))
		if !command.ID.Valid {
			return command, false
		}
	}
	if operation == "remove_contact" {
		return command, command.Confirm
	}
	if operation == "update_contact" &&
		command.Category == nil && command.Capabilities == nil && !command.OrganizationName.Present && !command.Name.Present &&
		!command.Phone.Present && !command.URL.Present && command.Hours == nil && command.VerifiedAt == nil && command.ExpiresAt == nil {
		return command, false
	}
	if command.Category != nil && !geo.ValidContactCategory(*command.Category) {
		return command, false
	}
	if command.Capabilities != nil {
		if !application.ValidContactCapabilities(*command.Capabilities) {
			return command, false
		}
		slices.Sort(*command.Capabilities)
	}
	if command.Hours != nil {
		if !geo.ValidHours(*command.Hours) {
			return command, false
		}
		slices.SortFunc(*command.Hours, func(a, b geo.Interval) int {
			if a.DayOfWeek != b.DayOfWeek {
				return cmp.Compare(a.DayOfWeek, b.DayOfWeek)
			}
			return cmp.Compare(a.OpensAt, b.OpensAt)
		})
	}
	for _, name := range []*application.OptionalContactText{&command.Name, &command.OrganizationName} {
		if name.Value != nil {
			*name.Value, valid = application.CleanDirectoryText(*name.Value, 120)
			if !valid {
				return command, false
			}
		}
	}
	if command.Phone.Value != nil {
		phone := *command.Phone.Value
		if !application.FormattedPhone.MatchString(phone) {
			return command, false
		}
		phone = application.PhoneSpacing.Replace(phone)
		if !application.E164Phone.MatchString(phone) {
			return command, false
		}
		*command.Phone.Value = phone
	}
	if command.URL.Value != nil && !application.ValidContactURL(*command.URL.Value) {
		return command, false
	}
	return command, true
}

func (s directoryHandler) changeContact(operation string) gin.HandlerFunc {
	return func(c *gin.Context) {
		command, ok := readContactCommand(c, operation)
		if !ok {
			writeStaffError(c, application.ErrInvalidInput)
			return
		}
		request, err := s.newDirectoryRequest(c, operation, command.ID, command)
		if err != nil {
			writeStaffError(c, err)
			return
		}

		ctx := c.Request.Context()
		result, err := s.ops.SaveContact(ctx, s.credentials(c), operation, command, request)
		if err != nil {
			writeStaffError(c, err)
			return
		}
		switch operation {
		case "create_contact":
			c.JSON(http.StatusCreated, result)
		case "remove_contact":
			c.Status(http.StatusNoContent)
		default:
			c.JSON(http.StatusOK, result)
		}
	}
}
