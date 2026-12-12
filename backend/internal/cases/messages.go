package cases

import (
	"context"
	"crypto/hmac"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/messaging"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	messageSendLimit  = 30
	messageSendWindow = time.Minute
)

var messageIDReused = &caseProblem{status: http.StatusConflict, code: "CLIENT_MESSAGE_ID_REUSED"}

type messageCommand struct {
	CaseID          pgtype.UUID
	AssignmentID    pgtype.UUID
	ClientMessageID pgtype.UUID
	PlainText       string
}

func currentMessageGrant(
	ctx context.Context, q *sqlc.Queries, caseID, actor pgtype.UUID,
) (sqlc.ReadCaseMessageGrantRow, error) {
	grant, err := q.ReadCaseMessageGrant(ctx, sqlc.ReadCaseMessageGrantParams{CaseID: caseID, ActorID: actor})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !grant.Reporter && grant.ResponderID != actor) {
		return grant, notFound
	}
	return grant, err
}

func (s *Handler) commitMessage(ctx context.Context, credentials identity.Credentials, key string, command messageCommand) (messaging.Message, error) {
	var result messaging.Message
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return result, err
	}
	defer tx.Rollback(ctx)
	if _, err := dbtx.SetLockTimeout(ctx, tx); err != nil {
		return result, err
	}
	q := sqlc.New(tx)
	accountID, err := s.auth(tx).Account(ctx, credentials)
	actor := pgtype.UUID(accountID)
	if err != nil {
		return result, err
	}
	// Serialize each sender across cases so both the HTTP key and rolling
	// send limit remain consistent for concurrent sends with different keys.
	lockDigest := s.digest("case-message-sender-lock-v1", actor.Bytes[:])
	if err := q.LockMessageSender(ctx, int64(binary.BigEndian.Uint64(lockDigest))); err != nil {
		return result, err
	}
	if err := s.cfg.LockForMessage(tx)(ctx, value.ID(command.CaseID)); err != nil {
		if errors.Is(err, contract.ErrNotFound) {
			return result, notFound
		}
		return result, err
	}
	grant, err := currentMessageGrant(ctx, q, command.CaseID, actor)
	if err != nil {
		return result, err
	}
	if grant.AssignmentID != command.AssignmentID {
		return result, caseAssignmentChanged
	}
	result, err = s.persistCaseMessage(ctx, q, actor, key, command)
	if err != nil {
		return result, err
	}
	return result, tx.Commit(ctx)
}

func (s *Handler) persistCaseMessage(
	ctx context.Context, q *sqlc.Queries, actor pgtype.UUID, key string, command messageCommand,
) (messaging.Message, error) {
	var result messaging.Message
	payload, err := json.Marshal(command)
	if err != nil {
		return result, err
	}
	digest := s.digest("case-message-command-v1", payload)
	keyDigest := s.digest("case-message-http-key-v1", []byte(key))
	replay, err := q.FindMessageRequest(ctx, sqlc.FindMessageRequestParams{AccountID: actor, KeyDigest: keyDigest})
	if err == nil && (replay.CaseID != command.CaseID || !hmac.Equal(replay.CommandDigest, digest)) {
		return result, keyReused
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return result, err
	}
	message, err := q.FindCaseMessage(ctx, sqlc.FindCaseMessageParams{
		CaseID: command.CaseID, SenderID: actor, ClientMessageID: command.ClientMessageID,
	})
	switch {
	case err == nil:
		if message.ModerationState != "visible" {
			return result, notFound
		}
		if !hmac.Equal(message.CommandDigest, digest) {
			return result, messageIDReused
		}
		if replay.MessageID.Valid && replay.MessageID != message.ID {
			return result, unavailable
		}
		result = messaging.NewMessage(message.ID, message.SenderID, message.PlainText, message.SentAt, message.AssignmentID)
	case !errors.Is(err, pgx.ErrNoRows):
		return result, err
	default:
		if replay.MessageID.Valid {
			return result, unavailable
		}
		if !s.cfg.ReportsEnabled {
			return result, readOnly
		}
		if err := enforceMessageRate(ctx, q, actor); err != nil {
			return result, err
		}
		result, err = insertCaseMessage(ctx, q, actor, command, digest)
		if err != nil {
			return result, err
		}
	}
	if replay.MessageID.Valid {
		return result, nil
	}
	err = q.RecordMessageRequest(ctx, sqlc.RecordMessageRequestParams{
		AccountID: actor, KeyDigest: keyDigest, CommandDigest: digest, CaseID: command.CaseID, MessageID: result.ID,
	})
	return result, err
}

func enforceMessageRate(ctx context.Context, q *sqlc.Queries, actor pgtype.UUID) error {
	at, err := q.CasePublicationClock(ctx)
	if err != nil {
		return err
	}
	oldest, err := q.MessageRateWindowStart(ctx, sqlc.MessageRateWindowStartParams{
		SenderID: actor, WindowStart: pgtype.Timestamptz{Time: at.Time.Add(-messageSendWindow), Valid: true},
		EventOffset: messageSendLimit - 1,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	left := oldest.Time.Add(messageSendWindow).Sub(at.Time)
	retry := max(1, int((left+time.Second-1)/time.Second))
	return &caseProblem{status: http.StatusTooManyRequests, code: "RATE_LIMITED", retryAfter: retry}
}

func insertCaseMessage(
	ctx context.Context, q *sqlc.Queries, actor pgtype.UUID, command messageCommand, digest []byte,
) (messaging.Message, error) {
	row, err := q.InsertCaseMessage(ctx, sqlc.InsertCaseMessageParams{
		CaseID: command.CaseID, AssignmentID: command.AssignmentID, SenderID: actor,
		ClientMessageID: command.ClientMessageID, CommandDigest: digest, PlainText: command.PlainText,
	})
	if err != nil {
		return messaging.Message{}, err
	}
	err = q.EnqueueAssignmentNotice(ctx, sqlc.EnqueueAssignmentNoticeParams{EventID: row.EventID, Kind: "case_message", At: row.SentAt})
	return messaging.NewMessage(row.ID, row.SenderID, row.PlainText, row.SentAt, row.AssignmentID), err
}

func (s *Handler) messageQuery(id pgtype.UUID, before, after string, limit int) authorizedRead {
	return func(ctx context.Context, q *sqlc.Queries, actor pgtype.UUID) (any, error) {
		if _, err := q.LockMessageCaseForRead(ctx, id); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, notFound
			}
			return nil, err
		}
		grant, err := currentMessageGrant(ctx, q, id, actor)
		if err != nil {
			return nil, err
		}
		page, err := messaging.ReadParticipantPage(
			ctx, q, s.cfg.CreateKey, id, actor, grant.AssignmentID, grant.Reporter, grant.ChatModerationRevision, before, after, limit,
		)
		if errors.Is(err, messaging.ErrInvalidCursor) {
			return nil, invalidInput
		}
		return page, err
	}
}
