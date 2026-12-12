package postgres

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/model"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Store) Grant(ctx context.Context, id, actor value.ID) (model.Grant, error) {
	g, err := s.q.ReadCaseGrant(ctx, sqlc.ReadCaseGrantParams{CaseID: pgtype.UUID(id), ActorID: pgtype.UUID(actor)})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Grant{}, contract.ErrNotFound
	}
	return model.Grant{Reporter: g.Reporter, AssignmentID: value.ID(g.AssignmentID)}, err
}

func (s Store) Public(ctx context.Context, id value.ID) (*model.PublicCase, error) {
	row, err := s.q.ReadPublicCaseDetail(ctx, pgtype.UUID(id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	result := NewPublicCase(row.ID, row.AnimalType, row.Situation, row.Status, row.ObservedAt, row.UpdatedAt, row.HasPublicPosition, row.PublicLon, row.PublicLat, row.PublicArea)
	return &result, nil
}

func (s Store) Participant(ctx context.Context, id, actor, assignment value.ID) (model.ParticipantCase, error) {
	rows, err := s.q.ReadOwnCasePage(ctx, sqlc.ReadOwnCasePageParams{
		CaseID: pgtype.UUID(id), AuthorID: pgtype.UUID(actor), Assignee: assignment.Valid, AssignmentID: pgtype.UUID(assignment), PageSize: 1,
	})
	if err != nil {
		return model.ParticipantCase{}, err
	}
	if len(rows) == 0 {
		return model.ParticipantCase{}, contract.ErrNotFound
	}
	return ProjectParticipant(rows[0]), nil
}

func (s Store) Participants(ctx context.Context, actor value.ID, assignee bool, w query.Window) ([]model.ParticipantCase, error) {
	rows, err := s.q.ReadOwnCasePage(ctx, sqlc.ReadOwnCasePageParams{
		AuthorID: pgtype.UUID(actor), Assignee: assignee, BeforeID: pgtype.UUID(w.Before.ID), BeforeTime: optionalStamp(w.Before.UpdatedAt), PageSize: int32(w.Limit),
	})
	if err != nil {
		return nil, err
	}
	entries := make([]model.ParticipantCase, len(rows))
	for i, row := range rows {
		entries[i] = ProjectParticipant(row)
	}
	return entries, nil
}

func (s Store) Former(ctx context.Context, actor value.ID, w query.Window) ([]model.Former, error) {
	rows, err := s.q.ReadClosedAssigneeCases(ctx, sqlc.ReadClosedAssigneeCasesParams{
		CaseID: pgtype.UUID(w.CaseID), ActorID: pgtype.UUID(actor), BeforeID: pgtype.UUID(w.Before.ID), BeforeTime: optionalStamp(w.Before.UpdatedAt), PageSize: int32(w.Limit),
	})
	if err != nil {
		return nil, err
	}
	entries := make([]model.Former, len(rows))
	for i, row := range rows {
		entries[i] = model.Former{Case: ProjectClosed(row), AssignmentID: value.ID(row.AssignmentID), UpdatedAt: row.UpdatedAt.Time.UTC(),
			Event: model.SafeEvent{ID: value.ID(row.EventID), Type: row.EventType, CreatedAt: row.EventAt.Time.UTC()}}
	}
	return entries, nil
}

func (s Store) Eligible(ctx context.Context, actor value.ID, w query.Window) ([]model.EligibleCase, error) {
	rows, err := s.q.ReadEligibleResponderCases(ctx, sqlc.ReadEligibleResponderCasesParams{
		CaseID: pgtype.UUID(w.CaseID), ActorID: pgtype.UUID(actor), BeforeID: pgtype.UUID(w.Before.ID), BeforeTime: optionalStamp(w.Before.UpdatedAt), PageSize: int32(w.Limit),
	})
	if err != nil {
		return nil, err
	}
	entries := make([]model.EligibleCase, len(rows))
	for i, row := range rows {
		entries[i] = ProjectEligible(row)
	}
	return entries, nil
}

func (s Store) Events(ctx context.Context, id value.ID, participant bool, after int64, limit int) ([]query.Event, error) {
	rows, err := s.q.ReadCaseEventPage(ctx, sqlc.ReadCaseEventPageParams{CaseID: pgtype.UUID(id), Participant: participant, AfterSequence: after, PageSize: int32(limit)})
	if err != nil {
		return nil, err
	}
	events := make([]query.Event, len(rows))
	for i, row := range rows {
		events[i] = query.Event{Safe: ProjectSafeEvent(row), Sequence: row.Sequence}
		if participant {
			event := ProjectParticipantEvent(row)
			events[i].Private = &event
		}
	}
	return events, nil
}
