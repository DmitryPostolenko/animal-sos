package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
)

func Messages(ctx context.Context, q *sqlc.Queries, query sqlc.ReadCaseMessagesAfterParams, forward bool) ([]sqlc.ReadCaseMessagesAfterRow, error) {
	if forward {
		return q.ReadCaseMessagesAfter(ctx, query)
	}
	rows, err := q.ReadCaseMessagesBefore(ctx, sqlc.ReadCaseMessagesBeforeParams(query))
	if err != nil {
		return nil, err
	}
	result := make([]sqlc.ReadCaseMessagesAfterRow, 0, len(rows))
	for _, row := range rows {
		result = append(result, sqlc.ReadCaseMessagesAfterRow(row))
	}
	return result, nil
}
