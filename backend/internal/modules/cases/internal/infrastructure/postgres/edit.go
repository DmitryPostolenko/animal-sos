package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/command"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Store) ReporterCase(ctx context.Context, id, author value.ID) (command.Editable, error) {
	row, err := s.q.LockReporterCaseForUpdate(ctx, sqlc.LockReporterCaseForUpdateParams{ID: pgtype.UUID(id), AuthorID: pgtype.UUID(author)})
	if errors.Is(err, pgx.ErrNoRows) {
		return command.Editable{}, contract.ErrNotFound
	}
	if err != nil {
		return command.Editable{}, err
	}
	return command.Editable{RegionID: value.ID(row.RegionID), Status: row.Status, Visibility: row.Visibility, Version: row.Version, AnimalType: row.AnimalType, Situation: row.Situation, Urgency: row.Urgency, Observations: row.Observations, ObservedAt: row.ObservedAt.Time}, nil
}

func (s Store) UpdateReceipt(ctx context.Context, k command.ReceiptKey) (*command.Receipt, error) {
	row, err := s.q.FindCaseUpdateRequest(ctx, sqlc.FindCaseUpdateRequestParams{AccountID: pgtype.UUID(k.Actor), KeyDigest: k.Key, At: timestamp(k.At)})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &command.Receipt{CaseID: value.ID(row.CaseID), Digest: row.CommandDigest}, nil
}

func (s Store) SaveUpdate(ctx context.Context, k command.ReceiptKey, r command.Receipt, expires time.Time) error {
	if err := s.q.DeleteExpiredCaseUpdateKey(ctx, sqlc.DeleteExpiredCaseUpdateKeyParams{AccountID: pgtype.UUID(k.Actor), KeyDigest: k.Key, At: timestamp(k.At)}); err != nil {
		return err
	}
	return s.q.RecordCaseUpdate(ctx, sqlc.RecordCaseUpdateParams{AccountID: pgtype.UUID(k.Actor), KeyDigest: k.Key, CommandDigest: r.Digest, CaseID: pgtype.UUID(r.CaseID), ExpiresAt: timestamp(expires)})
}

func (s Store) PatchAssignment(ctx context.Context, id value.ID) (command.ContactGrant, error) {
	row, err := s.q.LockCasePatchAssignment(ctx, pgtype.UUID(id))
	if errors.Is(err, pgx.ErrNoRows) {
		return command.ContactGrant{}, contract.ErrReassignmentRequired
	}
	return command.ContactGrant{ID: value.ID(row.ID), ResponderID: value.ID(row.ResponderID)}, err
}

func (s Store) PatchPoint(ctx context.Context, id value.ID) (geo.Point, error) {
	row, err := s.q.ReadCasePatchPoint(ctx, pgtype.UUID(id))
	return geo.Point{Lat: row.Lat, Lon: row.Lon}, err
}

func (s Store) UpdateLocation(ctx context.Context, id value.ID, change command.PointChange, at time.Time) error {
	p := sqlc.ApplyCaseLocationPatchParams{CaseID: pgtype.UUID(id), UpdatedAt: timestamp(at), Reproject: change.Reproject, ClearPublicArea: change.ClearPublicArea}
	if loc := change.Location; loc != nil {
		p.SetLocation = true
		p.Lat, p.Lon, p.Source = loc.Lat, loc.Lon, loc.Source
		if loc.AccuracyM != nil {
			p.AccuracyM = pgtype.Float8{Float64: *loc.AccuracyM, Valid: true}
		}
	}
	if change.Public != nil {
		p.PublicLat = pgtype.Float8{Float64: change.Public.Lat, Valid: true}
		p.PublicLon = pgtype.Float8{Float64: change.Public.Lon, Valid: true}
	}
	if change.Landmark != nil {
		p.SetLandmark = true
		p.PrivateLandmark = nullableText(change.Landmark.Value)
	}
	return s.q.ApplyCaseLocationPatch(ctx, p)
}

func (s Store) UpdateCase(ctx context.Context, id value.ID, u command.Editable, reevaluate bool, at time.Time) error {
	return s.q.ApplyCasePatch(ctx, sqlc.ApplyCasePatchParams{ID: pgtype.UUID(id), UpdatedAt: timestamp(at), AnimalType: u.AnimalType, Situation: u.Situation, Visibility: u.Visibility, Urgency: u.Urgency, Observations: u.Observations, ObservedAt: timestamp(u.ObservedAt), Reevaluate: reevaluate})
}

func (s Store) StillEligible(ctx context.Context, id, responder value.ID) (bool, error) {
	return s.q.CasePatchAssignmentMatches(ctx, sqlc.CasePatchAssignmentMatchesParams{CaseID: pgtype.UUID(id), ResponderID: pgtype.UUID(responder)})
}

func (s Store) SetSharing(ctx context.Context, id value.ID, share bool) error {
	return s.q.SetCasePatchPhoneSharing(ctx, sqlc.SetCasePatchPhoneSharingParams{ID: pgtype.UUID(id), ShareReporterPhone: share})
}

func (s Store) RecordEdit(ctx context.Context, e command.EditEvent) error {
	at := timestamp(e.At)
	event, err := s.q.InsertLifecycleEvent(ctx, sqlc.InsertLifecycleEventParams{CaseID: pgtype.UUID(e.ID), ActorID: pgtype.UUID(e.Author), Type: e.Type, At: at, AssignmentID: pgtype.UUID(e.Assignment), Visibility: "participant"})
	if err != nil {
		return err
	}
	if e.Notice != "" {
		return s.q.EnqueueAssignmentNotice(ctx, sqlc.EnqueueAssignmentNoticeParams{EventID: event, Kind: e.Notice, At: at})
	}
	if e.Dispatch {
		return s.q.EnqueueCaseDispatch(ctx, sqlc.EnqueueCaseDispatchParams{EventID: event, AvailableAt: at})
	}
	return nil
}

func (s Store) UpdateDetails(ctx context.Context, id value.ID, patch command.Patch) error {
	if patch.Description == nil && patch.ReporterIsNearby == nil && patch.ContactSharing == nil {
		return nil
	}
	details := sqlc.ApplyCasePrivatePatchParams{CaseID: pgtype.UUID(id)}
	if patch.Description != nil {
		details.SetDescription = true
		details.Description = nullableText(patch.Description.Value)
	}
	if patch.ReporterIsNearby != nil {
		details.ReporterIsNearby = pgtype.Bool{Bool: *patch.ReporterIsNearby, Valid: true}
	}
	if patch.ContactSharing != nil {
		details.SetPhone = true
		details.ReporterPhone = nullableText(patch.ContactSharing.Phone)
	}
	return s.q.ApplyCasePrivatePatch(ctx, details)
}
