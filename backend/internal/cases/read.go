package cases

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *service) readRequest(c *gin.Context, requiredAuth bool, read func(context.Context, *sqlc.Queries, pgtype.UUID) (any, error)) {
	c.Header("Cache-Control", "private, no-store")
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	defer tx.Rollback(ctx)
	q := sqlc.New(tx)
	var actor pgtype.UUID
	if requiredAuth || len(c.Request.Header.Values("Authorization")) > 0 {
		actor, err = s.auth.ActiveAccountInTx(c.Request.WithContext(ctx), q)
		if err != nil {
			writeCaseProblem(c, err)
			return
		}
	}
	result, err := read(ctx, q, actor)
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (s *service) getDetail(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := caseUUID(c.Param("id"))
	if !id.Valid || c.Request.URL.RawQuery != "" {
		writeCaseProblem(c, invalidInput)
		return
	}
	s.readRequest(c, false, func(ctx context.Context, q *sqlc.Queries, actor pgtype.UUID) (any, error) {
		grant, err := currentCaseGrant(ctx, q, id, actor)
		if errors.Is(err, notFound) {
			closed, err := closedAssigneeGrant(ctx, q, id, actor)
			if err != nil {
				return nil, err
			}
			if closed == nil {
				return nil, notFound
			}
			return projectClosedCase(*closed), nil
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
				return projectPreAcceptCase(eligible[0]), nil
			}
		}
		view, err := publicCaseView(ctx, q, id)
		if err == nil && view == nil {
			return nil, notFound
		}
		return view, err
	})
}

func publicCaseView(ctx context.Context, q *sqlc.Queries, id pgtype.UUID) (*publicCase, error) {
	row, err := q.ReadPublicCaseDetail(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	result := newPublicCase(row.ID, row.AnimalType, row.Situation, row.Status, row.ObservedAt,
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

func (s *service) listMine(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	params, limit, valid := readPageQuery(c.Request.URL.RawQuery, "scope")
	scope := params.Get("scope")
	if !valid || (scope != "reported" && scope != "accepted") {
		writeCaseProblem(c, invalidInput)
		return
	}
	s.readRequest(c, true, func(ctx context.Context, q *sqlc.Queries, actor pgtype.UUID) (any, error) {
		token := params.Get("cursor")
		if scope == "accepted" {
			return s.acceptedCasePage(ctx, q, actor, token, limit)
		}
		return s.participantPage(ctx, q, actor, scope, token, limit)
	})
}

func (s *service) participantPage(
	ctx context.Context, q *sqlc.Queries, actor pgtype.UUID, scope, token string, limit int,
) (responderCasePage[participantCase], error) {
	result := responderCasePage[participantCase]{
		Scope: scope, casePage: casePage[participantCase]{Items: []participantCase{}},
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
		result.Items = append(result.Items, projectOwnCase(row))
	}
	return result, nil
}

type safeEvent struct {
	ID        pgtype.UUID `json:"id"`
	Type      string      `json:"type"`
	CreatedAt time.Time   `json:"created_at"`
}

type participantEvent struct {
	safeEvent
	ActorLabel  *string           `json:"actor_label"`
	Outcome     *string           `json:"outcome"`
	Observation *eventObservation `json:"observation"`
}

type eventObservation struct {
	Observations []string  `json:"observations"`
	ObservedAt   time.Time `json:"observed_at"`
	PrivateNote  *string   `json:"private_note"`
}

func (s *service) listEvents(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := caseUUID(c.Param("id"))
	params, limit, valid := readPageQuery(c.Request.URL.RawQuery)
	if !valid || !id.Valid {
		writeCaseProblem(c, invalidInput)
		return
	}
	s.readRequest(c, false, func(ctx context.Context, q *sqlc.Queries, actor pgtype.UUID) (any, error) {
		grant, err := currentCaseGrant(ctx, q, id, actor)
		if errors.Is(err, notFound) {
			return readClosingEvent(ctx, q, id, actor, params.Get("cursor"))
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
		if token := params.Get("cursor"); token != "" && (!s.decodeCursor(cursorScope, token, &after) || after < 1) {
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
			items := make([]participantEvent, 0, len(rows))
			for _, row := range rows {
				items = append(items, participantEvent{
					safeEvent: projectSafeEvent(row), ActorLabel: textPointer(row.ActorLabel), Outcome: textPointer(lifecycleText(row.EventOutcome)),
					Observation: projectEventObservation(row),
				})
			}
			return struct {
				View string `json:"view"`
				casePage[participantEvent]
			}{View: view, casePage: casePage[participantEvent]{Items: items, NextCursor: next}}, nil
		}
		items := make([]safeEvent, 0, len(rows))
		for _, row := range rows {
			items = append(items, projectSafeEvent(row))
		}
		return struct {
			View string `json:"view"`
			casePage[safeEvent]
		}{View: view, casePage: casePage[safeEvent]{Items: items, NextCursor: next}}, nil
	})
}

func projectSafeEvent(row sqlc.ReadCaseEventPageRow) safeEvent {
	return safeEvent{ID: row.ID, Type: row.Type, CreatedAt: row.CreatedAt.Time.UTC()}
}

func projectEventObservation(row sqlc.ReadCaseEventPageRow) *eventObservation {
	if !row.ObservationID.Valid {
		return nil
	}
	return &eventObservation{
		Observations: row.Observations,
		ObservedAt:   row.ObservedAt.Time.UTC(),
		PrivateNote:  textPointer(row.PrivateNote),
	}
}
