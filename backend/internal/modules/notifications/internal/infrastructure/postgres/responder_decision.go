package postgres

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type ResponderDecisionInbox struct{ q *sqlc.Queries }

func BindResponderDecisionInbox(tx pgx.Tx) ResponderDecisionInbox {
	return ResponderDecisionInbox{q: sqlc.New(tx)}
}

func (s ResponderDecisionInbox) InsertResponderDecision(ctx context.Context, reviewID, recipientID value.ID, createdAt time.Time) error {
	return s.q.RecordResponderDecisionNotice(ctx, sqlc.RecordResponderDecisionNoticeParams{
		ReviewID: pgtype.UUID(reviewID), RecipientID: pgtype.UUID(recipientID), CreatedAt: pgtype.Timestamptz{Time: createdAt, Valid: true},
	})
}
