package admin

import (
	"context"
	"errors"
	"net/http"
	"time"
	_ "time/tzdata"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/geo"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type staffRegion struct {
	ID                  pgtype.UUID `json:"id"`
	Name                string      `json:"name"`
	Polygon             geo.Polygon `json:"polygon"`
	Enabled             bool        `json:"enabled"`
	Timezone            string      `json:"timezone"`
	OperatorHours       geo.Hours   `json:"operator_hours"`
	Locale              string      `json:"locale"`
	PublicGridM         int         `json:"public_grid_m"`
	ResponderRadiusMaxM int         `json:"responder_radius_max_m"`
}

type regionCommand struct {
	ID                  pgtype.UUID  `json:"-"`
	Name                *string      `json:"name"`
	Polygon             *geo.Polygon `json:"polygon"`
	Enabled             *bool        `json:"enabled"`
	Timezone            *string      `json:"timezone"`
	OperatorHours       *geo.Hours   `json:"operator_hours"`
	Locale              *string      `json:"locale"`
	PublicGridM         *int         `json:"public_grid_m"`
	ResponderRadiusMaxM *int         `json:"responder_radius_max_m"`
	Reason              string       `json:"reason"`
}

const staffRegionColumns = `
	id, name, ST_AsGeoJSON(polygon, 17, 0), enabled, timezone, operator_hours, locale,
	coalesce((policy_config->>'public_grid_m')::integer, 500),
	coalesce((policy_config->>'responder_radius_max_m')::integer, 50000)`

func (s *Service) listRegions(c *gin.Context) {
	listDirectory(s, c, "region", readStaffRegionPage, func(region staffRegion) pgtype.UUID { return region.ID })
}

func readStaffRegionPage(
	ctx context.Context, tx pgx.Tx, scope directoryScope, _ directoryFilters, after pgtype.UUID, limit int,
) ([]staffRegion, error) {
	rows, err := tx.Query(ctx, `
		SELECT `+staffRegionColumns+` FROM public.service_regions
		WHERE ($1::boolean OR id = ANY($2::uuid[]))
		  AND ($3::uuid IS NULL OR id > $3)
		ORDER BY id LIMIT $4`, scope.global, scope.regions, after, limit)
	if err != nil {
		return nil, err
	}
	return pgx.AppendRows(make([]staffRegion, 0), rows, func(row pgx.CollectableRow) (staffRegion, error) {
		return scanStaffRegion(row)
	})
}

func scanStaffRegion(row pgx.Row) (staffRegion, error) {
	var region staffRegion
	var geometry []byte
	err := row.Scan(&region.ID, &region.Name, &geometry, &region.Enabled, &region.Timezone, &region.OperatorHours,
		&region.Locale, &region.PublicGridM, &region.ResponderRadiusMaxM)
	if errors.Is(err, pgx.ErrNoRows) {
		return region, errStaffNotFound
	}
	if err != nil {
		return region, err
	}
	region.Polygon, err = geo.PolygonFromGeoJSON(geometry)
	return region, err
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
		var result staffRegion
		err = s.tx(ctx, func(tx pgx.Tx) error {
			actor, err := s.fullStaff(c, tx, true)
			if err != nil {
				return err
			}
			if !hasGlobalStaffRole(actor.Roles) {
				return denyDirectory(ctx, tx, actor, "region", "Global administrator grant required", errAccessDenied)
			}
			if err := requireDirectoryStepUp(ctx, tx, actor, "region"); err != nil {
				return err
			}
			if !create {
				result, err = scanStaffRegion(tx.QueryRow(ctx, `
					SELECT `+staffRegionColumns+` FROM public.service_regions WHERE id = $1 FOR UPDATE`, command.ID))
				if err != nil {
					return err
				}
			}
			replayID, err := request.replay(ctx, tx, actor.AccountID)
			if err != nil {
				return err
			}
			if replayID.Valid {
				if create {
					result, err = scanStaffRegion(tx.QueryRow(ctx, `
						SELECT `+staffRegionColumns+` FROM public.service_regions WHERE id = $1`, replayID))
				}
				return err
			}

			geometry, err := validateRegionGeometry(ctx, tx, command.Polygon)
			if err != nil {
				return err
			}
			result, err = writeStaffRegion(ctx, tx, command, geometry)
			if err != nil {
				return err
			}
			return request.record(ctx, tx, result.ID, auditEntry{
				ActorID: actor.AccountID, Action: "change_config", TargetType: "region",
				TargetID: result.ID, RegionID: result.ID, Reason: reason,
			})
		})
		if err != nil {
			writeStaffError(c, err)
			return
		}
		c.JSON(status, result)
	}
}

func validateRegionGeometry(ctx context.Context, tx pgx.Tx, polygon *geo.Polygon) (*string, error) {
	if polygon == nil {
		return nil, nil
	}
	geometry, err := polygon.GeoJSON()
	if err != nil {
		return nil, errInvalidInput
	}
	var valid bool
	if err := tx.QueryRow(ctx, "SELECT ST_IsValid(ST_GeomFromGeoJSON($1::text), 0)", geometry).Scan(&valid); err != nil {
		return nil, err
	}
	if !valid {
		return nil, errInvalidInput
	}
	return &geometry, nil
}

func writeStaffRegion(ctx context.Context, tx pgx.Tx, command regionCommand, geometry *string) (staffRegion, error) {
	if !command.ID.Valid {
		return scanStaffRegion(tx.QueryRow(ctx, `
			INSERT INTO public.service_regions (name, polygon, enabled, timezone, operator_hours, locale, policy_config)
			VALUES ($1, ST_GeomFromGeoJSON($2::text), $3, $4, $5, $6,
				jsonb_build_object('public_grid_m', $7::integer, 'responder_radius_max_m', $8::integer))
			RETURNING `+staffRegionColumns, command.Name, geometry, command.Enabled, command.Timezone, command.OperatorHours,
			command.Locale, command.PublicGridM, command.ResponderRadiusMaxM))
	}
	return scanStaffRegion(tx.QueryRow(ctx, `
		UPDATE public.service_regions
		SET name = coalesce($2, name), polygon = coalesce(ST_GeomFromGeoJSON($3::text), polygon),
			enabled = coalesce($4, enabled), timezone = coalesce($5, timezone),
			operator_hours = coalesce($6, operator_hours), locale = coalesce($7, locale),
			policy_config = policy_config || jsonb_strip_nulls(
				jsonb_build_object('public_grid_m', $8::integer, 'responder_radius_max_m', $9::integer))
		WHERE id = $1 RETURNING `+staffRegionColumns, command.ID, command.Name, geometry, command.Enabled, command.Timezone,
		command.OperatorHours, command.Locale, command.PublicGridM, command.ResponderRadiusMaxM))
}
