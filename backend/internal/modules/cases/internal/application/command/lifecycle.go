package command

import (
	"context"
	"crypto/hmac"
	"encoding/json"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/model"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/domain"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

const (
	Progress      = "progress"
	Complete      = "complete"
	Cancel        = "cancel"
	ReopenRequest = "reopen_request"
)

type LifecycleInput struct {
	CaseID                       value.ID
	Version                      int64
	Event, Outcome, Reason, Note string
}

type LifecycleReference struct {
	AssignmentID, ReviewID value.ID
}

type LifecycleRecord struct {
	Receipt
	LifecycleReference
}

type Transition interface {
	Milestones
	QueueReview(context.Context, int64, string, string, string) (value.ID, error)
	Close(context.Context, domain.Closure, value.ID) error
	Reopen(context.Context) error
	TouchMergeTarget(context.Context, string) error
}

type Transitions interface {
	Transition(value.ID, value.ID, value.ID, time.Time) Transition
}

type LifecycleStore interface {
	ActorStore
	Views
	CaseLocks
	Transitions
	query.FormerReader
	Grant(context.Context, value.ID, value.ID) (model.Grant, error)
	LifecycleReceipt(context.Context, Request) (*LifecycleRecord, error)
	SaveLifecycle(context.Context, Request, LifecycleRecord, time.Time) error
	Review(context.Context, value.ID, value.ID, value.ID) (model.ReviewReceipt, error)
}

type Lifecycle struct {
	Work           application.Work[LifecycleStore]
	Digest         application.Digest
	ReportsEnabled bool
}

func (s Lifecycle) Execute(ctx context.Context, creds identity.Credentials, expected Expected, operation, key string, cmd LifecycleInput) (model.LifecycleResult, error) {
	return application.Execute(ctx, s.Work, creds, true, func(ctx context.Context, r LifecycleStore, actor value.ID) (model.LifecycleResult, error) {
		if expected.Err != nil {
			return nil, expected.Err
		}
		cmd.Version = expected.Version
		current, err := r.LockCase(ctx, cmd.CaseID, false)
		if err != nil {
			return nil, err
		}
		at, err := r.Clock(ctx)
		if err != nil {
			return nil, err
		}
		k := Request{ReceiptKey: ReceiptKey{Actor: actor, Key: s.Digest("case-lifecycle-key-v1", []byte(operation+"\x00"+key)), At: at}, Operation: operation}
		ref, err := s.record(ctx, r, current, k, cmd)
		if err != nil {
			return nil, err
		}
		return lifecycleResponse(ctx, r, cmd.CaseID, actor, operation, ref)
	})
}

func (s Lifecycle) record(ctx context.Context, r LifecycleStore, current Locked, k Request, cmd LifecycleInput) (LifecycleReference, error) {
	var ref LifecycleReference
	payload, err := json.Marshal(cmd)
	if err != nil {
		return ref, err
	}
	digest := s.Digest("case-lifecycle-command-v1", payload)
	replay, err := r.LifecycleReceipt(ctx, k)
	if err != nil {
		return ref, err
	}
	if replay != nil {
		if replay.CaseID != cmd.CaseID || !hmac.Equal(replay.Digest, digest) {
			return ref, contract.ErrKeyReused
		}
		return replay.LifecycleReference, nil
	}
	if !s.ReportsEnabled {
		return ref, contract.ErrReadOnly
	}
	ref, err = applyMobileLifecycle(ctx, r, current, k.Actor, k.Operation, cmd, k.At)
	if err != nil {
		return ref, err
	}
	return ref, r.SaveLifecycle(ctx, k, LifecycleRecord{Receipt: Receipt{CaseID: cmd.CaseID, Digest: digest}, LifecycleReference: ref}, k.At.Add(requestTTL))
}
