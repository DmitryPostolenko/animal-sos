package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/model"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Store) Active(ctx context.Context, id value.ID) (command.ContactGrant, error) {
	r, err := s.q.ReadActiveCaseAssignment(ctx, pgtype.UUID(id))
	if errors.Is(err, pgx.ErrNoRows) {
		return command.ContactGrant{}, nil
	}
	return command.ContactGrant{ID: value.ID(r.ID), ResponderID: value.ID(r.ResponderID)}, err
}

func (s Store) Transition(id, actor, assignment value.ID, at time.Time) command.Transition {
	return NewLifecycle(s.tx, pgtype.UUID(id), pgtype.UUID(actor), pgtype.UUID(assignment), timestamp(at))
}

func (s Store) LifecycleReceipt(ctx context.Context, k command.Request) (*command.LifecycleRecord, error) {
	r, err := s.q.FindCaseLifecycleRequest(ctx, sqlc.FindCaseLifecycleRequestParams{AccountID: pgtype.UUID(k.Actor), Operation: k.Operation, KeyDigest: k.Key, At: timestamp(k.At)})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &command.LifecycleRecord{Receipt: command.Receipt{CaseID: value.ID(r.CaseID), Digest: r.CommandDigest},
		LifecycleReference: command.LifecycleReference{AssignmentID: value.ID(r.AssignmentID), ReviewID: value.ID(r.ReviewRequestID)}}, nil
}

func (s Store) SaveLifecycle(ctx context.Context, k command.Request, r command.LifecycleRecord, expires time.Time) error {
	return s.q.RecordCaseLifecycleRequest(ctx, sqlc.RecordCaseLifecycleRequestParams{
		AccountID: pgtype.UUID(k.Actor), Operation: k.Operation, KeyDigest: k.Key, CommandDigest: r.Digest,
		CaseID: pgtype.UUID(r.CaseID), AssignmentID: pgtype.UUID(r.AssignmentID), ReviewRequestID: pgtype.UUID(r.ReviewID), ExpiresAt: timestamp(expires),
	})
}

func (s Store) Review(ctx context.Context, review, id, actor value.ID) (model.ReviewReceipt, error) {
	r, err := s.q.ReadCaseReview(ctx, sqlc.ReadCaseReviewParams{ID: pgtype.UUID(review), CaseID: pgtype.UUID(id), ReporterID: pgtype.UUID(actor)})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.ReviewReceipt{}, contract.ErrNotFound
	}
	if err != nil {
		return model.ReviewReceipt{}, err
	}
	return model.ReviewReceipt{ID: value.ID(r.ID), CaseID: value.ID(r.CaseID), Type: r.Type, State: "queued", CreatedAt: r.CreatedAt.Time.UTC()}, nil
}
