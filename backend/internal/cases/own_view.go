package cases

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases/internal/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/jackc/pgx/v5/pgtype"
)

func ownCaseView(ctx context.Context, queries *sqlc.Queries, id, author pgtype.UUID) (query.ParticipantCase, error) {
	return participantDetail(ctx, queries, sqlc.ReadOwnCasePageParams{CaseID: id, AuthorID: author, PageSize: 1})
}

func assigneeView(ctx context.Context, queries *sqlc.Queries, id, actor, assignmentID pgtype.UUID) (query.ParticipantCase, error) {
	return participantDetail(ctx, queries, sqlc.ReadOwnCasePageParams{
		CaseID: id, AuthorID: actor, Assignee: true, AssignmentID: assignmentID, PageSize: 1,
	})
}

func participantDetail(ctx context.Context, queries *sqlc.Queries, input sqlc.ReadOwnCasePageParams) (query.ParticipantCase, error) {
	rows, err := queries.ReadOwnCasePage(ctx, input)
	if err != nil {
		return query.ParticipantCase{}, err
	}
	if len(rows) == 0 {
		return query.ParticipantCase{}, notFound
	}
	return query.ProjectParticipant(rows[0]), nil
}
