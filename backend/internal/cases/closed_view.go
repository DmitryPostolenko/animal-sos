package cases

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type closedCaseSummary struct {
	ID           pgtype.UUID `json:"id"`
	Status       string      `json:"status"`
	ClosedAt     time.Time   `json:"closed_at"`
	Outcome      *string     `json:"outcome"`
	CancelReason *string     `json:"cancel_reason"`
}

func closedAssigneeGrant(ctx context.Context, q *sqlc.Queries, id, actor pgtype.UUID) (*sqlc.ReadClosedAssigneeCaseRow, error) {
	if !actor.Valid {
		return nil, nil
	}
	row, err := q.ReadClosedAssigneeCase(ctx, sqlc.ReadClosedAssigneeCaseParams{CaseID: id, ActorID: actor})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func projectClosedCase(id pgtype.UUID, row sqlc.ReadClosedAssigneeCaseRow) closedCaseSummary {
	return closedCaseSummary{
		ID: id, Status: row.Status, ClosedAt: row.ClosedAt.Time.UTC(),
		Outcome: textPointer(row.Outcome), CancelReason: textPointer(row.CancelReason),
	}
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
