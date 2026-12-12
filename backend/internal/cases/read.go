package cases

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases/internal/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func readCaseDetail(ctx context.Context, q *sqlc.Queries, id, actor pgtype.UUID) (any, error) {
	grant, err := currentCaseGrant(ctx, q, id, actor)
	if errors.Is(err, notFound) {
		closed, err := closedAssigneeGrant(ctx, q, id, actor)
		if err != nil {
			return nil, err
		}
		if closed == nil {
			return nil, notFound
		}
		return query.ProjectClosed(*closed), nil
	}
	if err != nil {
		return nil, err
	}
	if grant.Reporter {
		return ownCaseView(ctx, q, id, actor)
	}
	if grant.AssignmentID.Valid {
		return assigneeView(ctx, q, id, actor, grant.AssignmentID)
	}
	if actor.Valid {
		eligible, err := q.ReadEligibleResponderCases(ctx, sqlc.ReadEligibleResponderCasesParams{
			ActorID: actor, CaseID: id, PageSize: 1,
		})
		if err != nil {
			return nil, err
		}
		if len(eligible) == 1 {
			return query.ProjectEligible(eligible[0]), nil
		}
	}
	view, err := publicCaseView(ctx, q, id)
	if err == nil && view == nil {
		return nil, notFound
	}
	return view, err
}

func publicCaseView(ctx context.Context, q *sqlc.Queries, id pgtype.UUID) (*query.PublicCase, error) {
	row, err := q.ReadPublicCaseDetail(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	result := query.NewPublicCase(row.ID, row.AnimalType, row.Situation, row.Status, row.ObservedAt,
		row.UpdatedAt, row.HasPublicPosition, row.PublicLon, row.PublicLat, row.PublicArea)
	return &result, nil
}

func currentCaseGrant(ctx context.Context, q *sqlc.Queries, id, actor pgtype.UUID) (sqlc.ReadCaseGrantRow, error) {
	grant, err := q.ReadCaseGrant(ctx, sqlc.ReadCaseGrantParams{CaseID: id, ActorID: actor})
	if errors.Is(err, pgx.ErrNoRows) {
		return grant, notFound
	}
	return grant, err
}

func (s *Handler) participantPage(
	ctx context.Context, q *sqlc.Queries, actor pgtype.UUID, scope, token string, limit int,
) (responderCasePage[query.ParticipantCase], error) {
	result := responderCasePage[query.ParticipantCase]{
		Scope: scope, casePage: casePage[query.ParticipantCase]{Items: []query.ParticipantCase{}},
	}
	cursorScope := "cases/" + scope + "/" + actor.String()
	var before casePagePosition
	if token != "" && (!s.decodeCursor(cursorScope, token, &before) || !before.ID.Valid || !before.UpdatedAt.Valid) {
		return result, invalidInput
	}
	rows, err := q.ReadOwnCasePage(ctx, sqlc.ReadOwnCasePageParams{
		AuthorID: actor, Assignee: scope != "reported",
		BeforeID: before.ID, BeforeTime: before.UpdatedAt, PageSize: int32(limit + 1),
	})
	if err != nil {
		return result, err
	}
	if len(rows) > limit {
		last := rows[limit-1]
		next := s.encodeCursor(cursorScope, casePagePosition{ID: last.ID, UpdatedAt: last.UpdatedAt})
		if next == "" {
			return result, unavailable
		}
		result.NextCursor = &next
		rows = rows[:limit]
	}
	for _, row := range rows {
		result.Items = append(result.Items, query.ProjectParticipant(row))
	}
	return result, nil
}

func (s *Handler) readEvents(ctx context.Context, q *sqlc.Queries, id, actor pgtype.UUID, cursor string, limit int) (any, error) {
	grant, err := currentCaseGrant(ctx, q, id, actor)
	if errors.Is(err, notFound) {
		return readClosingEvent(ctx, q, id, actor, cursor)
	}
	if err != nil {
		return nil, err
	}
	view := "safe"
	cursorScope := "cases/events/" + id.String() + "/safe"
	participant := grant.Reporter || grant.AssignmentID.Valid
	if grant.Reporter {
		cursorScope = "cases/events/" + id.String() + "/reported/" + actor.String()
	} else if grant.AssignmentID.Valid {
		cursorScope = "cases/events/" + id.String() + "/assigned/" + actor.String() + "/" + grant.AssignmentID.String()
	}
	if participant {
		view = "private"
	}
	var after int64
	if token := cursor; token != "" && (!s.decodeCursor(cursorScope, token, &after) || after < 1) {
		return nil, invalidInput
	}
	rows, err := q.ReadCaseEventPage(ctx, sqlc.ReadCaseEventPageParams{
		CaseID: id, Participant: participant, AfterSequence: after, PageSize: int32(limit + 1),
	})
	if err != nil {
		return nil, err
	}
	var next *string
	if len(rows) > limit {
		token := s.encodeCursor(cursorScope, rows[limit-1].Sequence)
		if token == "" {
			return nil, unavailable
		}
		next = &token
		rows = rows[:limit]
	}
	if participant {
		items := make([]query.ParticipantEvent, 0, len(rows))
		for _, row := range rows {
			items = append(items, query.ProjectParticipantEvent(row))
		}
		return struct {
			View string `json:"view"`
			casePage[query.ParticipantEvent]
		}{View: view, casePage: casePage[query.ParticipantEvent]{Items: items, NextCursor: next}}, nil
	}
	items := make([]query.SafeEvent, 0, len(rows))
	for _, row := range rows {
		items = append(items, query.ProjectSafeEvent(row))
	}
	return struct {
		View string `json:"view"`
		casePage[query.SafeEvent]
	}{View: view, casePage: casePage[query.SafeEvent]{Items: items, NextCursor: next}}, nil
}

type authorizedRead func(context.Context, *sqlc.Queries, pgtype.UUID) (any, error)

func (s *Handler) readAuthorized(ctx context.Context, credentials identity.Credentials, requiredAuth bool, read authorizedRead) (any, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	q := sqlc.New(tx)
	var actor pgtype.UUID
	if requiredAuth || credentials.Supplied() {
		actor, err = s.auth.ActiveAccountInTx(ctx, credentials, q)
		if err != nil {
			return nil, err
		}
	}
	result, err := read(ctx, q, actor)
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Handler) detailQuery(id pgtype.UUID) authorizedRead {
	return func(ctx context.Context, q *sqlc.Queries, actor pgtype.UUID) (any, error) {
		return readCaseDetail(ctx, q, id, actor)
	}
}

func (s *Handler) ownCasesQuery(scope, token string, limit int) authorizedRead {
	return func(ctx context.Context, q *sqlc.Queries, actor pgtype.UUID) (any, error) {

		if scope == "accepted" {
			return s.acceptedCasePage(ctx, q, actor, token, limit)
		}
		return s.participantPage(ctx, q, actor, scope, token, limit)
	}
}

func (s *Handler) eventsQuery(id pgtype.UUID, token string, limit int) authorizedRead {
	return func(ctx context.Context, q *sqlc.Queries, actor pgtype.UUID) (any, error) {
		return s.readEvents(ctx, q, id, actor, token, limit)
	}
}
