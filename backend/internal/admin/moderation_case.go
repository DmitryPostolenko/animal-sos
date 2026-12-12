package admin

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/admin/internal/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Service) applyCaseModeration(ctx context.Context, tx pgx.Tx, actor pgtype.UUID, item lockedStaffCase, action string) error {
	var visibility, state, animal, situation string
	var point geo.Point
	err := postgres.ReadCaseModeration(ctx, tx, item.ID).
		Scan(&visibility, &state, &animal, &situation, &point.Lat, &point.Lon)
	if err != nil {
		return err
	}
	nextVisibility, nextState := "listed", "normal"
	switch action {
	case "hide":
		nextVisibility, nextState = "hidden", "hidden"
	case "restrict":
		nextVisibility, nextState = "restricted", "restricted"
	case "restore":
		if state == "normal" {
			return staffTransitionDenied
		}
		if situation == "suspected_cruelty" {
			nextVisibility = "restricted"
		}
	}
	if nextVisibility == visibility && nextState == state {
		return nil
	}

	q := sqlc.New(tx)
	assignment, err := q.ReadActiveCaseAssignment(ctx, item.ID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	hidden := nextVisibility == "hidden"
	release := hidden && assignment.ID.Valid
	if item.Version == maxStaffCaseVersion || (release && item.Version == maxStaffCaseVersion-1) {
		return staffTransitionDenied
	}
	var publicPoint *geo.Point
	if nextVisibility == "listed" && animal != "bird" && animal != "wild_mammal" && animal != "reptile" {
		publicPoint, err = s.coverage(tx).PublicPoint(ctx, value.ID(item.RegionID), point, false)
		if err != nil {
			return err
		}
	}
	at, err := q.CasePublicationClock(ctx)
	if err != nil {
		return err
	}
	if release {
		if err = s.caseOps(tx).Revoke(ctx, value.ID(item.ID), value.ID(assignment.ID), value.ID(actor), cases.VisibilityModerated, at.Time); err != nil {
			return err
		}
	}
	relisted := nextVisibility == "listed" && visibility != "listed" && item.Status == "open"
	_, err = postgres.ModerateCase(ctx, tx, postgres.ModerateCaseParams{
		ID:             item.ID,
		NextVisibility: nextVisibility,
		NextState:      nextState,
		At:             at,
		Relisted:       relisted,
	})
	if err != nil {
		return err
	}
	var lat, lon *float64
	if publicPoint != nil {
		lat, lon = &publicPoint.Lat, &publicPoint.Lon
	}
	_, err = postgres.ChangeVisibility(ctx, tx, item.ID, lon, lat)
	if err != nil {
		return err
	}
	event, err := q.InsertLifecycleEvent(ctx, sqlc.InsertLifecycleEventParams{
		CaseID: item.ID, ActorID: actor, Type: "case_moderated", Visibility: "staff", At: at,
	})
	if err != nil {
		return err
	}
	if hidden && (item.Status == "open" || release) {
		return q.QueueAssignmentHandoff(ctx, item.ID)
	}
	if relisted {
		return q.EnqueueCaseDispatch(ctx, sqlc.EnqueueCaseDispatchParams{EventID: event, AvailableAt: at})
	}
	return nil
}

type moderateCaseInput struct {
	Action  string `json:"action"`
	Reason  string `json:"reason"`
	Version int64  `json:"version"`
}

func (s *Service) applyVisibility(
	ctx context.Context,
	credentials staffCredentials,
	id pgtype.UUID,
	request directoryRequest,
	version int64,
	command moderateCaseInput,
	reason string,
) (json.RawMessage, error) {
	var result json.RawMessage
	err := s.tx(ctx, func(tx pgx.Tx) error {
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
