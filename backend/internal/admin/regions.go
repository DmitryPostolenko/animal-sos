package admin

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin/internal/postgres"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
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

func readStaffRegionPage(
	ctx context.Context, tx pgx.Tx, scope directoryScope, _ directoryFilters, after pgtype.UUID, limit int,
) ([]staffRegion, error) {
	rows, err := postgres.RegionPage(ctx, tx, scope.global, scope.regions, after, limit)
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

func validateRegionGeometry(ctx context.Context, tx pgx.Tx, polygon *geo.Polygon) (*string, error) {
	if polygon == nil {
		return nil, nil
	}
	geometry, err := polygon.GeoJSON()
	if err != nil {
		return nil, errInvalidInput
	}
	var valid bool
	if err := postgres.ValidateGeometry(ctx, tx, geometry).Scan(&valid); err != nil {
		return nil, err
	}
	if !valid {
		return nil, errInvalidInput
	}
	return &geometry, nil
}

func writeStaffRegion(ctx context.Context, tx pgx.Tx, command regionCommand, geometry *string) (staffRegion, error) {
	if !command.ID.Valid {
		return scanStaffRegion(postgres.CreateRegion(ctx, tx, postgres.CreateRegionParams{
			Name:                command.Name,
			Geometry:            geometry,
			Enabled:             command.Enabled,
			Timezone:            command.Timezone,
			OperatorHours:       command.OperatorHours,
			Locale:              command.Locale,
			PublicGridM:         command.PublicGridM,
			ResponderRadiusMaxM: command.ResponderRadiusMaxM,
		}))
	}
	return scanStaffRegion(postgres.UpdateRegion(ctx, tx, postgres.UpdateRegionParams{
		ID:                  command.ID,
		Name:                command.Name,
		Geometry:            geometry,
		Enabled:             command.Enabled,
		Timezone:            command.Timezone,
		OperatorHours:       command.OperatorHours,
		Locale:              command.Locale,
		PublicGridM:         command.PublicGridM,
		ResponderRadiusMaxM: command.ResponderRadiusMaxM,
	}))
}

func (s *Service) saveRegion(
	ctx context.Context,
	credentials staffCredentials,
	create bool,
	command regionCommand,
	request directoryRequest,
	reason string,
) (staffRegion, error) {
	var result staffRegion
	err := s.tx(ctx, func(tx pgx.Tx) error {
		actor, err := s.fullStaff(ctx, credentials, tx, true)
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
			result, err = scanStaffRegion(postgres.LockRegion(ctx, tx, command.ID))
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
				result, err = scanStaffRegion(postgres.Region(ctx, tx, replayID))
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
	return result, err
}
