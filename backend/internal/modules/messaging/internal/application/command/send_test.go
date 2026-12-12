package command

import (
	"context"
	"errors"
	"testing"
	"time"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type messages struct {
	grant      application.Grant
	receipt    *Receipt
	stored     *Stored
	limited    bool
	enqueueErr error
	calls      string
}

func id(n byte) value.ID { return value.ID{Bytes: [16]byte{n}, Valid: true} }
func (r *messages) Account(context.Context, identity.Credentials) (value.ID, error) {
	r.calls += "account "
	return id(1), nil
}
func (r *messages) LockSender(context.Context, int64) error  { r.calls += "sender "; return nil }
func (r *messages) LockCase(context.Context, value.ID) error { r.calls += "case "; return nil }
func (r *messages) Grant(context.Context, value.ID, value.ID) (application.Grant, error) {
	r.calls += "grant "
	return r.grant, nil
}
func (r *messages) Request(context.Context, value.ID, []byte) (*Receipt, error) {
	r.calls += "request "
	return r.receipt, nil
}
func (r *messages) Existing(context.Context, value.ID, value.ID, value.ID) (*Stored, error) {
	r.calls += "existing "
	return r.stored, nil
}
func (r *messages) Rate(_ context.Context, _ value.ID, window time.Duration, offset int32) (time.Duration, bool, error) {
	if window != time.Minute || offset != 29 {
		return 0, false, errors.New("changed rate")
	}
	r.calls += "rate "
	return 1200 * time.Millisecond, r.limited, nil
}
func (r *messages) Insert(_ context.Context, sender value.ID, in Input, digest []byte) (contract.Message, value.ID, error) {
	r.calls += "insert "
	r.stored = &Stored{Message: contract.Message{ID: id(4), AssignmentID: in.AssignmentID, SenderID: sender}, Digest: digest, Visible: true}
	return r.stored.Message, id(5), nil
}
func (r *messages) Enqueue(_ context.Context, event value.ID, _ time.Time) error {
	if event != id(5) {
		return errors.New("wrong event")
	}
	r.calls += "enqueue "
	return r.enqueueErr
}
func (r *messages) Record(_ context.Context, _ value.ID, _ []byte, receipt Receipt) error {
	r.calls += "record "
	r.receipt = &receipt
	return nil
}

func TestSend(t *testing.T) {
	ctx := t.Context()
	in := Input{CaseID: id(2), AssignmentID: id(3), ClientMessageID: id(6)}
	r := &messages{grant: application.Grant{AssignmentID: in.AssignmentID, Reporter: true}}
	s := Send{Work: func(ctx context.Context, run func(context.Context, Store) error) error { return run(ctx, r) }}
	send := func() (contract.Message, error) {
		r.calls = ""
		return s.Execute(ctx, identity.Credentials{}, "key", in)
	}
	if _, err := send(); !errors.Is(err, ErrReadOnly) {
		t.Fatal("read-only write")
	}
	s.Enabled = true
	r.limited = true
	var rate RateLimit
	if _, err := send(); !errors.As(err, &rate) || rate.Retry != 2 || r.stored != nil {
		t.Fatal("limit not enforced")
	}
	r.limited = false
	r.enqueueErr = errors.New("outbox unavailable")
	if got, err := send(); !errors.Is(err, r.enqueueErr) || r.receipt != nil || got.ID.Valid {
		t.Fatal("failed enqueue acknowledged")
	}
	r.stored = nil
	r.enqueueErr = nil
	const check = "account sender case grant "
	if got, err := send(); err != nil || got.ID != id(4) || r.calls != check+"request existing rate insert enqueue record " {
		t.Fatalf("send %q %v", r.calls, err)
	}
	s.Enabled = false
	if got, err := send(); err != nil || got.ID != id(4) || r.calls != check+"request existing " {
		t.Fatal("replay repeated a write")
	}
	in.PlainText = "changed"
	if _, err := send(); !errors.Is(err, ErrKey) {
		t.Fatal("accepted different command")
	}
	r.receipt = nil
	if _, err := send(); !errors.Is(err, ErrClientID) {
		t.Fatal("accepted reused message ID")
	}
	r.stored.Visible = false
	if _, err := send(); !errors.Is(err, application.ErrMissing) {
		t.Fatal("disclosed hidden message")
	}
	r.grant.AssignmentID = id(9)
	if _, err := send(); !errors.Is(err, application.ErrChanged) || r.calls != check {
		t.Fatal("replay reached old assignment")
	}
	r.grant.Reporter = false
	if _, err := send(); !errors.Is(err, application.ErrMissing) || r.calls != check {
		t.Fatal("disclosed revoked conversation")
	}
}
