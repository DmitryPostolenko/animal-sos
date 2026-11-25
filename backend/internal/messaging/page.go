package messaging

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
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
	scope := pageScope{
		caseID: caseID, assignmentID: currentAssignment, reporterHistory: reporter,
		tokenBinding: "peer/v1/" + caseID.String() + "/" + actor.String() + "/" + currentAssignment.String(),
	}
	if reporter {
		scope.assignmentID = pgtype.UUID{}
		scope.tokenBinding += "/reporter"
	}
	if revision != 0 {
		scope.tokenBinding += "/moderation/" + strconv.FormatInt(revision, 10)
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
		caseID: caseID, staffHistory: true, tokenBinding: "staff/v1/" + caseID.String() + "/" + scope,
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
	rows, err := messageRows(ctx, q, scope, start, forward, limit+1)
	if err != nil {
		return result, err
	}
	more := len(rows) > limit
	if more {
		rows = rows[:limit]
	}
	result.Items = make([]Message, 0, len(rows))
	for _, row := range rows {
		result.Items = append(result.Items, NewMessage(row.ID, row.SenderID, row.PlainText, row.SentAt, row.AssignmentID))
	}
	if len(rows) == 0 && forward && raw != "" {
		result.AfterCursor = raw
		return result, nil
	}
	latest := position{}
	if len(rows) > 0 {
		index := 0
		if forward {
			index = len(rows) - 1
		}
		latest = position{Time: rows[index].SentAt, ID: rows[index].ID}
	}
	result.AfterCursor, err = encodePosition(codec, afterScope, latest)
	if err != nil || !more {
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

func messageRows(
	ctx context.Context, q *sqlc.Queries, scope pageScope, start position, forward bool, count int,
) ([]sqlc.ReadCaseMessagesAfterRow, error) {
	query := sqlc.ReadCaseMessagesAfterParams{
		CaseID: scope.caseID, AssignmentID: scope.assignmentID, ReporterHistory: scope.reporterHistory, StaffHistory: scope.staffHistory,
		CursorTime: start.Time, CursorID: start.ID, PageSize: int32(count),
	}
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
