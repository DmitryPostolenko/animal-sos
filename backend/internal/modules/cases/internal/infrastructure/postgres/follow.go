package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Store) RemoveFollow(ctx context.Context, id, actor value.ID) error {
	return s.q.RemoveCaseFollow(ctx, sqlc.RemoveCaseFollowParams{CaseID: pgtype.UUID(id), UserID: pgtype.UUID(actor)})
}

func (s Store) FollowStatus(ctx context.Context, id value.ID) (string, error) {
	status, err := s.q.LockPublicCaseForFollowUp(ctx, pgtype.UUID(id))
	if errors.Is(err, pgx.ErrNoRows) {
		return "", contract.ErrNotFound
	}
	return status, err
}

func (s Store) FollowReceipt(ctx context.Context, k command.Request) (*command.FollowRecord, error) {
	r, err := s.q.FindCaseFollowUpRequest(ctx, sqlc.FindCaseFollowUpRequestParams{AccountID: pgtype.UUID(k.Actor), Operation: k.Operation, KeyDigest: k.Key, At: timestamp(k.At)})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &command.FollowRecord{Receipt: command.Receipt{CaseID: value.ID(r.CaseID), Digest: r.CommandDigest}, ObservationID: value.ID(r.ObservationID)}, nil
}

func (s Store) Witness(ctx context.Context, observation, id, actor value.ID) (command.WitnessReceipt, error) {
	r, err := s.q.ReadWitnessReceipt(ctx, sqlc.ReadWitnessReceiptParams{ID: pgtype.UUID(observation), CaseID: pgtype.UUID(id), AuthorID: pgtype.UUID(actor)})
	if errors.Is(err, pgx.ErrNoRows) {
		return command.WitnessReceipt{}, contract.ErrNotFound
	}
	if err != nil {
		return command.WitnessReceipt{}, err
	}
	return command.WitnessReceipt{ID: value.ID(r.ID), CaseID: value.ID(r.CaseID), CreatedAt: r.CreatedAt.Time.UTC()}, nil
}

func (s Store) Observe(ctx context.Context, caseID, author value.ID, observation command.Observation, now time.Time) (command.WitnessReceipt, error) {
	id, actor, at, q := pgtype.UUID(caseID), pgtype.UUID(author), timestamp(now), s.q
	event, err := q.InsertCasePatchedEvent(ctx, sqlc.InsertCasePatchedEventParams{
		CaseID: id, Type: "observations_added", ActorID: actor, CreatedAt: at,
	})
	if err != nil {
		return command.WitnessReceipt{}, err
	}
	observationID, err := q.InsertWitnessObservation(ctx, sqlc.InsertWitnessObservationParams{
		CaseID: id, EventID: event, AuthorID: actor, Observations: observation.Observations,
		ObservedAt:  pgtype.Timestamptz{Time: observation.ObservedAt, Valid: true},
		PrivateNote: nullableText(observation.PrivateNote), CreatedAt: at,
	})
	return command.WitnessReceipt{ID: value.ID(observationID), CaseID: caseID, CreatedAt: at.Time.UTC()}, err
}

func (s Store) SaveFollow(ctx context.Context, k command.Request, r command.FollowRecord, source string, expires time.Time) error {
	id, actor, at := pgtype.UUID(r.CaseID), pgtype.UUID(k.Actor), timestamp(k.At)
	if err := s.q.EnsureCaseFollow(ctx, sqlc.EnsureCaseFollowParams{CaseID: id, UserID: actor, Source: source, CreatedAt: at}); err != nil {
		return err
	}
	if err := s.q.DeleteExpiredCaseFollowUpKey(ctx, sqlc.DeleteExpiredCaseFollowUpKeyParams{AccountID: actor, Operation: k.Operation, KeyDigest: k.Key, At: at}); err != nil {
		return err
	}
	return s.q.RecordCaseFollowUp(ctx, sqlc.RecordCaseFollowUpParams{AccountID: actor, Operation: k.Operation, KeyDigest: k.Key, CommandDigest: r.Digest, CaseID: id, ObservationID: pgtype.UUID(r.ObservationID), ExpiresAt: timestamp(expires)})
}
