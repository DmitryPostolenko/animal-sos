package application

import (
	"context"
	"errors"

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type RegionCommand struct {
	ID                  value.ID     `json:"-"`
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
	ctx context.Context, tx DirectoryStore, scope directoryScope, _ directoryFilters, after value.ID, limit int,
) ([]geo.StaffRegion, error) {
	return tx.Geo().RegionPage(ctx, scope.global, scope.regions, after, limit)
}

func (s Directory) SaveRegion(
	ctx context.Context,
	credentials Credentials,
	create bool,
	command RegionCommand,
	request Request,
	reason string,
) (geo.StaffRegion, error) {
	var result geo.StaffRegion
	err := s.Work(ctx, func(ctx context.Context, tx DirectoryStore) error {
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
			result, err = tx.Geo().LockRegion(ctx, command.ID)
			if errors.Is(err, value.ErrMissing) {
				return ErrStaffNotFound
			}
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
				result, err = tx.Geo().Region(ctx, replayID)
				if errors.Is(err, value.ErrMissing) {
					return ErrStaffNotFound
				}
			}
			return err
		}

		result, err = tx.Geo().SaveRegion(ctx, geo.RegionChange{
			ID:                  command.ID,
			Name:                command.Name,
			Polygon:             command.Polygon,
			Enabled:             command.Enabled,
			Timezone:            command.Timezone,
			OperatorHours:       command.OperatorHours,
			Locale:              command.Locale,
			PublicGridM:         command.PublicGridM,
			ResponderRadiusMaxM: command.ResponderRadiusMaxM,
		})
		if errors.Is(err, geo.ErrInvalidRegionGeometry) {
			return ErrInvalidInput
		}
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

func (s Directory) ListRegions(ctx context.Context, c Credentials, query string) (directoryPage[geo.StaffRegion], error) {
	filters, limit, cursor, err := ParseDirectoryQuery(query, "region")
	if err != nil {
		return directoryPage[geo.StaffRegion]{}, err
	}
	return loadDirectory(ctx, s.Access, s.Work, c, filters, "region", cursor, readStaffRegionPage, limit, func(v geo.StaffRegion) value.ID { return v.ID })
}
