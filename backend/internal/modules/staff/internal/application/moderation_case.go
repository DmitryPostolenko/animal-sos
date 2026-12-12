package application

import (
	"context"
	"encoding/json"
	"errors"
	moderation "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/contract"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

func (s Moderation) applyCaseModeration(ctx context.Context, tx ModerationStore, actor value.ID, item lockedStaffCase, action string) error {
	current, err := tx.Cases().ReadCaseModeration(ctx, item.ID)
	if err != nil {
		return err
	}
	nextVisibility, nextState, ok := moderation.CaseVisibility(current.State, current.Situation, action)
	if !ok {
		return staffTransitionDenied
	}
	if nextVisibility == current.Visibility && nextState == current.State {
		return nil
	}

	q := tx.Cases()
	assignment, err := q.Assignment(ctx, item.ID)
	if err != nil && !errors.Is(err, value.ErrMissing) {
		return err
	}
	hidden := nextVisibility == "hidden"
	release := hidden && assignment.Valid
	if item.Version == MaxStaffCaseVersion || (release && item.Version == MaxStaffCaseVersion-1) {
		return staffTransitionDenied
	}
	var publicPoint *geo.Point
	if nextVisibility == "listed" && current.Animal != "bird" && current.Animal != "wild_mammal" && current.Animal != "reptile" {
		publicPoint, err = tx.Coverage().PublicPoint(ctx, item.RegionID, geo.Point{Lat: current.Lat, Lon: current.Lon}, false)
		if err != nil {
			return err
		}
	}
	at, err := q.Clock(ctx)
	if err != nil {
		return err
	}
	if release {
		if err = tx.Lifecycle().Revoke(ctx, item.ID, assignment, actor, cases.VisibilityModerated, at); err != nil {
			return err
		}
	}
	relisted := nextVisibility == "listed" && current.Visibility != "listed" && item.Status == "open"
	err = tx.Cases().ModerateCase(ctx, cases.StaffModerateCaseParams{
		ID:             item.ID,
		NextVisibility: nextVisibility,
		NextState:      nextState,
		At:             &at,
		Relisted:       relisted,
	})
	if err != nil {
		return err
	}
	var lat, lon *float64
	if publicPoint != nil {
		lat, lon = &publicPoint.Lat, &publicPoint.Lon
	}
	err = tx.Cases().ChangeVisibility(ctx, item.ID, lon, lat)
	if err != nil {
		return err
	}
	event, err := q.RecordModeration(ctx, item.ID, actor, at)
	if err != nil {
		return err
	}
	if hidden && (item.Status == "open" || release) {
		return q.Handoff(ctx, item.ID)
	}
	if relisted {
		return q.Dispatch(ctx, event, at)
	}
	return nil
}

type ModerateCaseInput struct {
	Action  string `json:"action"`
	Reason  string `json:"reason"`
	Version int64  `json:"version"`
}

func (s Moderation) ApplyVisibility(
	ctx context.Context,
	credentials Credentials,
	id value.ID,
	request Request,
	version int64,
	command ModerateCaseInput,
	reason string,
) (json.RawMessage, error) {
	var result json.RawMessage
	err := s.Work(ctx, func(ctx context.Context, tx ModerationStore) error {
		actor, err := s.fullStaff(ctx, credentials, tx, true)
		if err != nil {
			return err
		}
		if err = requireDirectoryStepUp(ctx, tx, actor, "case"); err != nil {
			return err
		}
		records, err := lockStaffCases(ctx, tx, actor, true, id)
		if err != nil {
			return err
		}
		entry := records[id]
		replay, err := request.replay(ctx, tx, actor.AccountID)
		if err != nil {
			return err
		}
		if !replay.Valid {
			if entry.Version != version {
				return staffCaseVersionConflict
			}
			if err = s.applyCaseModeration(ctx, tx, actor.AccountID, entry, command.Action); err != nil {
				return err
			}
			if err = request.record(ctx, tx, id, auditEntry{ActorID: actor.AccountID, TargetID: id,
				RegionID: entry.RegionID, TargetType: "case", Action: "moderate", Reason: reason}); err != nil {
				return err
			}
		}
		if err = insertAudit(ctx, tx, auditEntry{ActorID: actor.AccountID, TargetID: id, RegionID: entry.RegionID,
			TargetType: "case", Action: "read_private", Reason: "Staff case projection after moderation"}); err != nil {
			return err
		}
		result, err = readStaffCase(ctx, tx, id, scopeDirectory(actor.Roles))
		return err
	})
	return result, err
}
