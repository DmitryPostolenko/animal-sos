package command

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"time"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

const (
	messageSendLimit  = 30
	messageSendWindow = time.Minute
)

var (
	ErrKey      = errors.New("message key reused")
	ErrClientID = errors.New("client message id reused")
	ErrReadOnly = errors.New("messaging paused")
	ErrReceipt  = errors.New("inconsistent message receipt")
)

type RateLimit struct{ Retry int }

func (e RateLimit) Error() string { return "message rate exceeded" }

// Field names and order are part of the stored HMAC.
type Input struct {
	CaseID          value.ID
	AssignmentID    value.ID
	ClientMessageID value.ID
	PlainText       string
}

type Receipt struct {
	Case, Message value.ID
	Digest        []byte
}

type Stored struct {
	Message contract.Message
	Digest  []byte
	Visible bool
}

type Store interface {
	application.Access
	LockSender(context.Context, int64) error
	LockCase(context.Context, value.ID) error
	Request(context.Context, value.ID, []byte) (*Receipt, error)
	Existing(ctx context.Context, id, sender, clientID value.ID) (*Stored, error)
	Rate(ctx context.Context, sender value.ID, window time.Duration, offset int32) (time.Duration, bool, error)
	Insert(context.Context, value.ID, Input, []byte) (contract.Message, value.ID, error)
	Enqueue(context.Context, value.ID, time.Time) error
	Record(context.Context, value.ID, []byte, Receipt) error
}

type Send struct {
	Work    application.Work[Store]
	Enabled bool
	Key     [32]byte
}

func (s Send) Execute(ctx context.Context, c identity.Credentials, key string, in Input) (contract.Message, error) {
	var result contract.Message
	err := s.Work(ctx, func(ctx context.Context, r Store) error {
		actor, err := r.Account(ctx, c)
		if err != nil {
			return err
		}
		if !actor.Valid {
			return identity.ErrRequired
		}
		lock := s.digest("case-message-sender-lock-v1", actor.Bytes[:])
		if err = r.LockSender(ctx, int64(binary.BigEndian.Uint64(lock))); err != nil {
			return err
		}
		if err = r.LockCase(ctx, in.CaseID); err != nil {
			return err
		}
		grant, err := application.Current(ctx, r, in.CaseID, actor)
		if err != nil {
			return err
		}
		if !grant.AssignmentID.Valid || grant.AssignmentID != in.AssignmentID {
			return application.ErrChanged
		}
		result, err = s.persist(ctx, r, actor, key, in)
		return err
	})
	if err != nil {
		return contract.Message{}, err
	}
	return result, nil
}

func (s Send) digest(purpose string, data []byte) []byte {
	mac := hmac.New(sha256.New, s.Key[:])
	mac.Write([]byte(purpose + "\x00"))
	mac.Write(data)
	return mac.Sum(nil)
}
