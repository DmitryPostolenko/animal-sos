package postgres

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// Use the staff history view for sender deletion, case erasure and retention.
// Participant visibility does not restrict a scoped moderator reviewing an appeal.
func ReportMessage(tx pgx.Tx) contract.StaffReportMessage {
	return func(ctx context.Context, caseID, messageID value.ID) (contract.ReportedMessage, error) {
		row := tx.QueryRow(ctx, `SELECT id, plain_text, sent_at FROM public.case_message_history
			WHERE case_id=$1 AND id=$2`, pgtype.UUID(caseID), pgtype.UUID(messageID))
		var out contract.ReportedMessage
		if err := row.Scan((*pgtype.UUID)(&out.ID), &out.PlainText, &out.SentAt); err != nil {
			return contract.ReportedMessage{}, dbtx.Result(err)
		}
		out.SentAt = out.SentAt.UTC()
		return out, nil
	}
}

func message(id, sender pgtype.UUID, text string, at pgtype.Timestamptz, assignment pgtype.UUID) contract.Message {
	return contract.Message{ID: value.ID(id), SenderID: value.ID(sender), PlainText: text, SentAt: at.Time.UTC(), AssignmentID: value.ID(assignment)}
}

func (s Store) Messages(ctx context.Context, f query.Filter) ([]contract.Message, error) {
	p := sqlc.ReadCaseMessagesAfterParams{CaseID: pgtype.UUID(f.Case), AssignmentID: pgtype.UUID(f.Assignment), ReporterHistory: f.Reporter, StaffHistory: f.Staff, CursorID: pgtype.UUID(f.Start.ID), PageSize: int32(f.Limit)}
	if f.Start.Time != nil {
		p.CursorTime = pgtype.Timestamptz{Time: *f.Start.Time, Valid: true}
	}
	out := make([]contract.Message, 0, f.Limit)
	if f.Forward {
		rows, err := s.q.ReadCaseMessagesAfter(ctx, p)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			out = append(out, message(r.ID, r.SenderID, r.PlainText, r.SentAt, r.AssignmentID))
		}
	} else {
		rows, err := s.q.ReadCaseMessagesBefore(ctx, sqlc.ReadCaseMessagesBeforeParams(p))
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			out = append(out, message(r.ID, r.SenderID, r.PlainText, r.SentAt, r.AssignmentID))
		}
	}
	return out, nil
}
