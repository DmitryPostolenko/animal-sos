package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/internal/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s Store) Request(ctx context.Context, actor value.ID, key []byte) (*command.Receipt, error) {
	row, err := s.q.FindMessageRequest(ctx, sqlc.FindMessageRequestParams{AccountID: pgtype.UUID(actor), KeyDigest: key})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &command.Receipt{Case: value.ID(row.CaseID), Message: value.ID(row.MessageID), Digest: row.CommandDigest}, nil
}

func (s Store) Existing(ctx context.Context, id, sender, client value.ID) (*command.Stored, error) {
	row, err := s.q.FindCaseMessage(ctx, sqlc.FindCaseMessageParams{CaseID: pgtype.UUID(id), SenderID: pgtype.UUID(sender), ClientMessageID: pgtype.UUID(client)})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &command.Stored{Message: message(row.ID, row.SenderID, row.PlainText, row.SentAt, row.AssignmentID), Digest: row.CommandDigest, Visible: row.ModerationState == "visible"}, nil
}

func (s Store) Rate(ctx context.Context, sender value.ID, window time.Duration, offset int32) (time.Duration, bool, error) {
	at, err := s.q.CasePublicationClock(ctx)
	if err != nil {
		return 0, false, err
	}
	oldest, err := s.q.MessageRateWindowStart(ctx, sqlc.MessageRateWindowStartParams{SenderID: pgtype.UUID(sender), WindowStart: pgtype.Timestamptz{Time: at.Time.Add(-window), Valid: true}, EventOffset: offset})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return oldest.Time.Add(window).Sub(at.Time), true, nil
}

func (s Store) Insert(ctx context.Context, actor value.ID, in command.Input, digest []byte) (contract.Message, value.ID, error) {
	row, err := s.q.InsertCaseMessage(ctx, sqlc.InsertCaseMessageParams{
		CaseID: pgtype.UUID(in.CaseID), AssignmentID: pgtype.UUID(in.AssignmentID), SenderID: pgtype.UUID(actor),
		ClientMessageID: pgtype.UUID(in.ClientMessageID), CommandDigest: digest, PlainText: in.PlainText})
	if err != nil {
		return contract.Message{}, value.ID{}, err
	}
	return message(row.ID, row.SenderID, row.PlainText, row.SentAt, row.AssignmentID), value.ID(row.EventID), nil
}

func (s Store) Enqueue(ctx context.Context, event value.ID, at time.Time) error {
	return s.q.EnqueueAssignmentNotice(ctx, sqlc.EnqueueAssignmentNoticeParams{EventID: pgtype.UUID(event), Kind: "case_message", At: pgtype.Timestamptz{Time: at, Valid: true}})
}

func (s Store) Record(ctx context.Context, actor value.ID, key []byte, p command.Receipt) error {
	return s.q.RecordMessageRequest(ctx, sqlc.RecordMessageRequestParams{AccountID: pgtype.UUID(actor), KeyDigest: key, CommandDigest: p.Digest, CaseID: pgtype.UUID(p.Case), MessageID: pgtype.UUID(p.Message)})
}
