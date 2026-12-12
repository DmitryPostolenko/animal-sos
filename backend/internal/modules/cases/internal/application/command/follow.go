package command

import (
	"context"
	"crypto/hmac"
	"encoding/json"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

const (
	followOperation      = "case.follow"
	observationOperation = "case.observation"
)

type Observation struct {
	Observations []string  `json:"observations"`
	ObservedAt   time.Time `json:"observed_at"`
	PrivateNote  *string   `json:"private_note"`
}

type WitnessReceipt struct {
	ID        value.ID  `json:"id"`
	CaseID    value.ID  `json:"case_id"`
	CreatedAt time.Time `json:"created_at"`
}

type FollowRecord struct {
	Receipt
	ObservationID value.ID
}

type FollowStore interface {
	ActorStore
	RemoveFollow(context.Context, value.ID, value.ID) error
	FollowStatus(context.Context, value.ID) (string, error)
	FollowReceipt(context.Context, Request) (*FollowRecord, error)
	Witness(context.Context, value.ID, value.ID, value.ID) (WitnessReceipt, error)
	Observe(context.Context, value.ID, value.ID, Observation, time.Time) (WitnessReceipt, error)
	SaveFollow(context.Context, Request, FollowRecord, string, time.Time) error
}

type FollowUp struct {
	Work           application.Work[FollowStore]
	ReportsEnabled bool
	Digest         application.Digest
}

func (s FollowUp) Execute(ctx context.Context, credentials identity.Credentials, id value.ID, key string, observation *Observation, remove bool) (WitnessReceipt, error) {
	return application.Execute(ctx, s.Work, credentials, true, func(ctx context.Context, r FollowStore, actor value.ID) (WitnessReceipt, error) {
		if remove {
			// Removing a preference remains possible even if the case disappeared.
			return WitnessReceipt{}, r.RemoveFollow(ctx, id, actor)
		}
		return s.save(ctx, r, id, actor, key, observation)
	})
}

func (s FollowUp) save(ctx context.Context, r FollowStore, id, actor value.ID, key string, observation *Observation) (WitnessReceipt, error) {
	status, err := r.FollowStatus(ctx, id)
	if err != nil {
		return WitnessReceipt{}, err
	}
	at, err := r.Clock(ctx)
	if err != nil {
		return WitnessReceipt{}, err
	}
	operation, source := followOperation, "direct"
	if observation != nil {
		operation, source = observationOperation, "observation"
	}
	payload, err := json.Marshal(struct {
		CaseID      value.ID     `json:"case_id"`
		Observation *Observation `json:"observation"`
	}{CaseID: id, Observation: observation})
	if err != nil {
		return WitnessReceipt{}, err
	}
	keyDigest := s.Digest("case-follow-up-http-key-v1", []byte(operation+"\x00"+key))
	digest := s.Digest("case-follow-up-http-command-v1", payload)

	k := Request{ReceiptKey: ReceiptKey{Actor: actor, At: at, Key: keyDigest}, Operation: operation}
	replay, err := r.FollowReceipt(ctx, k)
	if err != nil {
		return WitnessReceipt{}, err
	}
	if replay != nil {
		if replay.CaseID != id || !hmac.Equal(replay.Digest, digest) {
			return WitnessReceipt{}, contract.ErrKeyReused
		}
		if observation == nil {
			return WitnessReceipt{}, nil
		}
		return r.Witness(ctx, replay.ObservationID, id, actor)
	}
	var result WitnessReceipt
	if observation != nil {
		if !s.ReportsEnabled {
			return result, contract.ErrReadOnly
		}
		if status != "open" {
			return result, contract.ErrTransition
		}
		if observation.ObservedAt.After(at.Add(5 * time.Minute)) {
			return result, contract.ErrInvalid
		}
		result, err = r.Observe(ctx, id, actor, *observation, at)
		if err != nil {
			return WitnessReceipt{}, err
		}
	}
	record := FollowRecord{Receipt: Receipt{CaseID: id, Digest: digest}, ObservationID: result.ID}
	return result, r.SaveFollow(ctx, k, record, source, at.Add(requestTTL))
}
