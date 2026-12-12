package application

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

var (
	ErrInvalid  = errors.New("VALIDATION_FAILED")
	ErrNotFound = errors.New("NOT_FOUND")
	ErrBusy     = errors.New("REQUEST_IN_PROGRESS")
	ErrReused   = domain.ErrReused
	ErrConflict = domain.ErrConflict
	ErrLimited  = domain.ErrLimited
)

func ValidReport(target, reason string) bool { return domain.ValidReport(target, reason) }

type Receipt struct {
	ID     value.ID `json:"id"`
	Status string   `json:"status"`
}

type Command struct {
	TargetType  string
	ID          value.ID
	Reason      string
	Explanation *string
}

type Target struct{ Case, Peer value.ID }
type Request struct {
	Actor                    value.ID
	Operation                string
	Command                  Command
	KeyDigest, CommandDigest []byte
}

type Repository interface {
	Discover(context.Context, value.ID, Command) (Target, error)
	LockPair(context.Context, value.ID, value.ID) error
	LockCase(context.Context, Target, value.ID) (value.ID, error)
	CheckGrant(context.Context, Target, value.ID, Command) error
	LockDecision(context.Context, value.ID, value.ID) (value.ID, error)
	Previous(context.Context, Request) (value.ID, []byte, error)
	Receipt(context.Context, value.ID, Request) (Receipt, error)
	Limited(context.Context, value.ID) (bool, error)
	Submit(context.Context, Request, value.ID, value.ID) (Receipt, error)
	Appeal(context.Context, Command, value.ID) (Receipt, error)
	Record(context.Context, Request, value.ID) error
}

type Reports struct {
	Work func(context.Context, identity.Credentials, func(context.Context, value.ID, Repository) error) error
	Key  [32]byte
}

func (s Reports) digest(domain string, data []byte) []byte {
	mac := hmac.New(sha256.New, s.Key[:])
	mac.Write([]byte(domain))
	mac.Write([]byte{0})
	mac.Write(data)
	return mac.Sum(nil)
}

func (s Reports) Submit(ctx context.Context, credentials identity.Credentials, operation, key string, cmd Command) (Receipt, error) {
	data, err := json.Marshal(cmd)
	if err != nil {
		return Receipt{}, err
	}
	var out Receipt
	err = s.Work(ctx, credentials, func(ctx context.Context, actor value.ID, store Repository) error {
		r := &submission{store: store, req: Request{Actor: actor, Operation: operation, Command: cmd, KeyDigest: s.digest("report-key-v1", []byte(key)), CommandDigest: s.digest("report-command-v1", data)}}
		if err := Apply(ctx, r, operation, r.req.CommandDigest); err != nil {
			return err
		}
		out = r.out
		return nil
	})
	return out, err
}

type submission struct {
	store                              Repository
	req                                Request
	out                                Receipt
	region, caseID, decision, previous value.ID
}

func (r *submission) Authorize(ctx context.Context) error {
	actor, cmd := r.req.Actor, r.req.Command
	if r.req.Operation == "appeal" {
		id, err := r.store.LockDecision(ctx, cmd.ID, actor)
		r.decision = id
		return err
	}
	if !ValidReport(cmd.TargetType, cmd.Reason) {
		return ErrInvalid
	}
	if cmd.TargetType == "user" && actor == cmd.ID {
		return ErrNotFound
	}
	t, err := r.store.Discover(ctx, actor, cmd)
	if err != nil {
		return err
	}
	if t.Peer != actor {
		if err := r.store.LockPair(ctx, actor, t.Peer); err != nil {
			return err
		}
	}
	region, err := r.store.LockCase(ctx, t, actor)
	if err != nil {
		return err
	}
	r.region, r.caseID = region, t.Case
	return r.store.CheckGrant(ctx, t, actor, cmd)
}

func (r *submission) Previous(ctx context.Context) ([]byte, bool, error) {
	id, digest, err := r.store.Previous(ctx, r.req)
	r.previous = id
	return digest, id.Valid, err
}

func (r *submission) Replay(ctx context.Context) error {
	out, err := r.store.Receipt(ctx, r.previous, r.req)
	r.out = out
	return err
}

func (r *submission) Submit(ctx context.Context) error {
	limited, err := r.store.Limited(ctx, r.req.Actor)
	if err != nil {
		return err
	}
	if limited {
		return ErrLimited
	}
	out, err := r.store.Submit(ctx, r.req, r.region, r.caseID)
	r.out = out
	return err
}

func (r *submission) Appeal(ctx context.Context) error {
	if !r.decision.Valid {
		return ErrConflict
	}
	out, err := r.store.Appeal(ctx, r.req.Command, r.decision)
	r.out = out
	return err
}

func (r *submission) Record(ctx context.Context) error { return r.store.Record(ctx, r.req, r.out.ID) }
