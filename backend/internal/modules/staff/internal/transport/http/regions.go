package transport

import (
	"net/http"
	"time"
	_ "time/tzdata"

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/internal/application"
	"github.com/gin-gonic/gin"
)

func (s directoryHandler) listRegions(c *gin.Context) {
	result, err := s.ops.ListRegions(c.Request.Context(), s.credentials(c), c.Request.URL.RawQuery)
	if err != nil {
		writeStaffError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func readRegionCommand(c *gin.Context, create bool) (application.RegionCommand, bool) {
	fields := []string{"name", "polygon", "enabled", "timezone", "operator_hours", "locale"}
	required, optional := []string{"reason"}, []string{"public_grid_m", "responder_radius_max_m"}
	if create {
		required = append(required, fields...)
	} else {
		optional = append(optional, fields...)
	}
	var command application.RegionCommand
	if !readDirectoryObject(c, 2<<20, required, optional, nil, &command) {
		return command, false
	}
	var valid bool
	command.Reason, valid = application.CleanDirectoryText(command.Reason, 500)
	if !valid {
		return command, false
	}
	if !create {
		command.ID = application.ParseID(c.Param("id"))
		if !command.ID.Valid ||
			(command.Name == nil && command.Polygon == nil && command.Enabled == nil && command.Timezone == nil &&
				command.OperatorHours == nil && command.Locale == nil && command.PublicGridM == nil && command.ResponderRadiusMaxM == nil) {
			return command, false
		}
	}
	if command.Name != nil {
		*command.Name, valid = application.CleanDirectoryText(*command.Name, 120)
		if !valid {
			return command, false
		}
	}
	if command.Timezone != nil {
		if *command.Timezone == "" || *command.Timezone == "Local" || len(*command.Timezone) > 64 {
			return command, false
		}
		if _, err := time.LoadLocation(*command.Timezone); err != nil {
			return command, false
		}
	}
	if command.Locale != nil && !geo.ValidLocale(*command.Locale) {
		return command, false
	}
	if command.OperatorHours != nil && !geo.ValidHours(*command.OperatorHours) {
		return command, false
	}
	if command.PublicGridM != nil && (*command.PublicGridM < 250 || *command.PublicGridM > 5000) {
		return command, false
	}
	if command.ResponderRadiusMaxM != nil && (*command.ResponderRadiusMaxM < 1000 || *command.ResponderRadiusMaxM > 50000) {
		return command, false
	}
	if create {
		if command.PublicGridM == nil {
			command.PublicGridM = new(500)
		}
		if command.ResponderRadiusMaxM == nil {
			command.ResponderRadiusMaxM = new(50000)
		}
	}
	return command, true
}

func (s directoryHandler) changeRegion(create bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		command, ok := readRegionCommand(c, create)
		if !ok {
			writeStaffError(c, application.ErrInvalidInput)
			return
		}
		operation, reason := "update_region", "Manual region update"
		status := http.StatusOK
		if create {
			operation, reason = "create_region", "Manual region creation"
			status = http.StatusCreated
		}
		request, err := s.newDirectoryRequest(c, operation, command.ID, command)
		if err != nil {
			writeStaffError(c, err)
			return
		}

		ctx := c.Request.Context()
		result, err := s.ops.SaveRegion(ctx, s.credentials(c), create, command, request, reason)
		if err != nil {
			writeStaffError(c, err)
			return
		}
		c.JSON(status, result)
	}
}
