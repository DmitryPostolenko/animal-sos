package cases

import (
	"bytes"
	"context"
	"slices"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/jackc/pgx/v5/pgtype"
)

type closedCaseSummary struct {
	ID           pgtype.UUID `json:"id"`
	Status       string      `json:"status"`
	ClosedAt     time.Time   `json:"closed_at"`
	Outcome      *string     `json:"outcome"`
	CancelReason *string     `json:"cancel_reason"`
}

func closedAssigneeGrant(ctx context.Context, q *sqlc.Queries, id, actor pgtype.UUID) (*sqlc.ReadClosedAssigneeCasesRow, error) {
	if !actor.Valid {
		return nil, nil
	}
	rows, err := q.ReadClosedAssigneeCases(ctx, sqlc.ReadClosedAssigneeCasesParams{
		CaseID: id, ActorID: actor, PageSize: 1,
	})
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

func projectClosedCase(row sqlc.ReadClosedAssigneeCasesRow) closedCaseSummary {
	return closedCaseSummary{
		ID: row.ID, Status: row.Status, ClosedAt: row.ClosedAt.Time.UTC(),
		Outcome: textPointer(row.Outcome), CancelReason: textPointer(row.CancelReason),
	}
}

func (s *service) acceptedCasePage(
	ctx context.Context, q *sqlc.Queries, actor pgtype.UUID, token string, limit int,
) (responderCasePage[any], error) {
	result := responderCasePage[any]{Scope: "accepted", casePage: casePage[any]{Items: []any{}}}
	scope := "cases/accepted/" + actor.String()
	var before casePagePosition
	if token != "" && (!s.decodeCursor(scope, token, &before) || !before.ID.Valid || !before.UpdatedAt.Valid) {
		return result, invalidInput
	}
	active, err := q.ReadOwnCasePage(ctx, sqlc.ReadOwnCasePageParams{
		AuthorID: actor, Assignee: true, BeforeID: before.ID, BeforeTime: before.UpdatedAt, PageSize: int32(limit + 1),
	})
	if err != nil {
		return result, err
	}
	closed, err := q.ReadClosedAssigneeCases(ctx, sqlc.ReadClosedAssigneeCasesParams{
		ActorID: actor, BeforeID: before.ID, BeforeTime: before.UpdatedAt, PageSize: int32(limit + 1),
	})
	if err != nil {
		return result, err
	}

	type entry struct {
		casePagePosition
		view any
	}
	items := make([]entry, 0, len(active)+len(closed))
	for _, row := range active {
		items = append(items, entry{casePagePosition{ID: row.ID, UpdatedAt: row.UpdatedAt}, projectOwnCase(row)})
	}
	for _, row := range closed {
		items = append(items, entry{casePagePosition{ID: row.ID, UpdatedAt: row.UpdatedAt}, projectClosedCase(row)})
	}
	slices.SortFunc(items, func(a, b entry) int {
		if byTime := b.UpdatedAt.Time.Compare(a.UpdatedAt.Time); byTime != 0 {
			return byTime
		}
		return bytes.Compare(b.ID.Bytes[:], a.ID.Bytes[:])
	})
	if len(items) > limit {
		next := s.encodeCursor(scope, items[limit-1].casePagePosition)
		if next == "" {
			return result, unavailable
		}
		result.NextCursor = &next
		items = items[:limit]
	}
	for _, item := range items {
		result.Items = append(result.Items, item.view)
	}
	return result, nil
}

func readClosingEvent(ctx context.Context, q *sqlc.Queries, id, actor pgtype.UUID, cursor string) (any, error) {
	grant, err := closedAssigneeGrant(ctx, q, id, actor)
	if err != nil {
		return nil, err
	}
	if grant == nil {
		return nil, notFound
	}
	if cursor != "" {
		return nil, invalidInput
	}
	event := safeEvent{ID: grant.EventID, Type: grant.EventType, CreatedAt: grant.EventAt.Time.UTC()}
	return struct {
		View string `json:"view"`
		casePage[safeEvent]
	}{View: "safe", casePage: casePage[safeEvent]{Items: []safeEvent{event}}}, nil
}
