package admin

import (
	"net/http"
	"time"
	_ "time/tzdata" // The API image has no system zone database.

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Service) listRegions(c *gin.Context) {
	listDirectory(s, c, "region", readStaffRegionPage, func(region staffRegion) pgtype.UUID { return region.ID })
}

func readRegionCommand(c *gin.Context, create bool) (regionCommand, bool) {
	fields := []string{"name", "polygon", "enabled", "timezone", "operator_hours", "locale"}
	required, optional := []string{"reason"}, []string{"public_grid_m", "responder_radius_max_m"}
	if create {
		required = append(required, fields...)
	} else {
		optional = append(optional, fields...)
	}
	var command regionCommand
	if !readDirectoryObject(c, 2<<20, required, optional, nil, &command) {
		return command, false
	}
	var valid bool
	command.Reason, valid = cleanDirectoryText(command.Reason, 500)
	if !valid {
		return command, false
	}
	if !create {
		command.ID = readUUID(c.Param("id"))
		if !command.ID.Valid ||
			(command.Name == nil && command.Polygon == nil && command.Enabled == nil && command.Timezone == nil &&
				command.OperatorHours == nil && command.Locale == nil && command.PublicGridM == nil && command.ResponderRadiusMaxM == nil) {
			return command, false
		}
	}
	if command.Name != nil {
		*command.Name, valid = cleanDirectoryText(*command.Name, 120)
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

func (s *Service) changeRegion(create bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		command, ok := readRegionCommand(c, create)
		if !ok {
			writeStaffError(c, errInvalidInput)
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
		result, err := s.saveRegion(ctx, s.credentials(c), create, command, request, reason)
		if err != nil {
			writeStaffError(c, err)
			return
		}
		c.JSON(status, result)
	}
}
