package application

import (
	"context"
	"errors"

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type RegionCommand struct {
	ID                  value.ID
	Name                *string
	Polygon             *geo.Polygon
	Enabled             *bool
	Timezone            *string
	OperatorHours       *geo.Hours
	Locale              *string
	PublicGridM         *int
	ResponderRadiusMaxM *int
	Reason              string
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

		wasDisabled := !create && !result.Enabled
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
		if wasDisabled && result.Enabled {
			if err := tx.RegionCoordination().ResumeMissedDispatches(ctx, result.ID); err != nil {
				return err
			}
		}
		if !create && result.Enabled && (wasDisabled || command.ResponderRadiusMaxM != nil || command.Polygon != nil) {
			if err := tx.RegionCoordination().RetireRestoredRegionHolds(ctx, result.ID); err != nil {
				return err
			}
		}
		return request.record(ctx, tx, result.ID, auditEntry{
			ActorID: actor.AccountID, Action: "change_config", TargetType: "region",
			TargetID: result.ID, RegionID: result.ID, Reason: reason,
		})
	})
	return result, err
}

func (s Directory) ListRegions(ctx context.Context, c Credentials, query string) (DirectoryPage[geo.StaffRegion], error) {
	filters, limit, cursor, err := ParseDirectoryQuery(query, "region")
	if err != nil {
		return DirectoryPage[geo.StaffRegion]{}, err
	}
	return loadDirectory(ctx, s.Access, s.Work, c, filters, "region", cursor, readStaffRegionPage, limit, func(v geo.StaffRegion) value.ID { return v.ID })
}
