package messaging

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/messaging/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/messaging/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/messaging/internal/postgres"
	"github.com/jackc/pgx/v5/pgtype"
)

var ErrInvalidCursor = errors.New("invalid message cursor")

type Message struct {
	ID           pgtype.UUID `json:"id"`
	SenderID     pgtype.UUID `json:"sender_id"`
	PlainText    string      `json:"plain_text"`
	SentAt       time.Time   `json:"sent_at"`
	AssignmentID pgtype.UUID `json:"assignment_id"`
}

func NewMessage(id, senderID pgtype.UUID, text string, at pgtype.Timestamptz, assignmentID pgtype.UUID) Message {
	return Message{ID: id, SenderID: senderID, PlainText: text, SentAt: at.Time.UTC(), AssignmentID: assignmentID}
}

type Page struct {
	Items       []Message `json:"items"`
	NextCursor  *string   `json:"next_cursor"`
	AfterCursor string    `json:"after_cursor"`
}

type position struct {
	Time pgtype.Timestamptz `json:"sent_at"`
	ID   pgtype.UUID        `json:"id"`
}

type pageScope struct {
	caseID          pgtype.UUID
	assignmentID    pgtype.UUID
	reporterHistory bool
	staffHistory    bool
	tokenBinding    string
}

// ReadParticipantPage uses a current grant obtained while holding the case lock.
func ReadParticipantPage(
	ctx context.Context, q *sqlc.Queries, key [32]byte,
	caseID, actor, currentAssignment pgtype.UUID, reporter bool, revision int64, before, after string, limit int,
) (Page, error) {
	audience := domain.Participant{CaseID: caseID.String(), ActorID: actor.String(), AssignmentID: currentAssignment.String(), Reporter: reporter, Revision: revision}
	scope := pageScope{caseID: caseID, assignmentID: currentAssignment, reporterHistory: reporter, tokenBinding: audience.Binding()}
	if reporter {
		scope.assignmentID = pgtype.UUID{}
	}
	forward := after != ""
	raw := before
	if forward {
		raw = after
	}
	return readPage(ctx, q, key, scope, raw, forward, limit)
}

// ReadStaffPage expects an independently authorized case scope and a transaction
// that audits this read before releasing the response to the staff client.
func ReadStaffPage(
	ctx context.Context, q *sqlc.Queries, key [32]byte, scope string, caseID pgtype.UUID, after string, limit int,
) (Page, error) {
	return readPage(ctx, q, key, pageScope{
		caseID: caseID, staffHistory: true, tokenBinding: domain.StaffBinding(caseID.String(), scope),
	}, after, true, limit)
}

func readPage(
	ctx context.Context, q *sqlc.Queries, key [32]byte, scope pageScope, raw string, forward bool, limit int,
) (Page, error) {
	var result Page
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return result, err
	}
	codec, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return result, err
	}
	beforeScope, afterScope := "case-messages/before/"+scope.tokenBinding, "case-messages/after/"+scope.tokenBinding
	var start position
	if raw != "" {
		binding := beforeScope
		if forward {
			binding = afterScope
		}
		start, err = decodePosition(codec, binding, raw)
		if err != nil || (!forward && !start.ID.Valid) {
			return result, ErrInvalidCursor
		}
	}
	rows, err := postgres.Messages(ctx, q, sqlc.ReadCaseMessagesAfterParams{CaseID: scope.caseID, AssignmentID: scope.assignmentID, ReporterHistory: scope.reporterHistory, StaffHistory: scope.staffHistory, CursorTime: start.Time, CursorID: start.ID, PageSize: int32(limit + 1)}, forward)
	if err != nil {
		return result, err
	}
	window := application.ReadWindow(len(rows), limit, forward, raw != "")
	rows = rows[:window.Count]
	result.Items = make([]Message, 0, len(rows))
	for _, row := range rows {
		result.Items = append(result.Items, NewMessage(row.ID, row.SenderID, row.PlainText, row.SentAt, row.AssignmentID))
	}
	if window.KeepCursor {
		result.AfterCursor = raw
		return result, nil
	}
	latest := position{}
	if len(rows) > 0 {
		index := window.Latest
		latest = position{Time: rows[index].SentAt, ID: rows[index].ID}
	}
	result.AfterCursor, err = encodePosition(codec, afterScope, latest)
	if err != nil || !window.More {
		return result, err
	}
	if forward {
		result.NextCursor = &result.AfterCursor
		return result, nil
	}
	last := rows[len(rows)-1]
	next, err := encodePosition(codec, beforeScope, position{Time: last.SentAt, ID: last.ID})
	result.NextCursor = &next
	return result, err
}

func encodePosition(codec cipher.AEAD, scope string, position position) (string, error) {
	data, err := json.Marshal(position)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(codec.Seal(nil, nil, data, []byte(scope))), nil
}

func decodePosition(codec cipher.AEAD, scope, raw string) (position, error) {
	if len(raw) > 1024 {
		return position{}, ErrInvalidCursor
	}
	data, err := base64.RawURLEncoding.Strict().DecodeString(raw)
	if err != nil || base64.RawURLEncoding.EncodeToString(data) != raw {
		return position{}, ErrInvalidCursor
	}
	payload, err := codec.Open(nil, nil, data, []byte(scope))
	if err != nil {
		return position{}, ErrInvalidCursor
	}
	var result position
	if err := json.Unmarshal(payload, &result); err != nil || result.Time.Valid != result.ID.Valid {
		return position{}, ErrInvalidCursor
	}
	return result, nil
}
