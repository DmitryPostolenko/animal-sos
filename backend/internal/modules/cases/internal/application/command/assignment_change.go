package command

import (
	"context"
	"crypto/hmac"
	"encoding/json"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/model"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/domain"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

const ClaimOperation = "case.claim"
const ReleaseOperation = "case.release"

type AssignmentInput struct {
	CaseID  value.ID `json:"case_id"`
	Version int64    `json:"version"`
	Reason  string   `json:"reason"`
}

type Request struct {
	ReceiptKey
	Operation string
}

type AssignmentRecord struct {
	Receipt
	AssignmentID value.ID
}

type Locked struct {
	AuthorID value.ID
	Status   string
	Version  int64
	Listed   bool
}

type Awards interface {
	Assignments
	ReleaseStore
}

type CaseLocks interface {
	LockCase(context.Context, value.ID, bool) (Locked, error)
}

type AwardStore interface {
	Clock(context.Context) (time.Time, error)
	Assignments(value.ID, time.Time) Awards
	LockPair(context.Context, value.ID, value.ID) error
}

type Views interface {
	ParticipantReader
	Public(context.Context, value.ID) (*model.PublicCase, error)
}

type AssignmentStore interface {
	ActorStore
	Views
	CaseLocks
	AwardStore
	LockProfile(context.Context, value.ID) error
	AssignmentReceipt(context.Context, Request) (*AssignmentRecord, error)
	SaveAssignment(context.Context, Request, AssignmentRecord, time.Time) error
}

type ChangeAssignment struct {
	Work           application.Work[AssignmentStore]
	Digest         application.Digest
	ReportsEnabled bool
}

func (s ChangeAssignment) Execute(ctx context.Context, creds identity.Credentials, expected Expected, operation, key string, cmd AssignmentInput) (model.Detail, error) {
	return application.Execute(ctx, s.Work, creds, true, func(ctx context.Context, r AssignmentStore, actor value.ID) (model.Detail, error) {
		if expected.Err != nil {
			return nil, expected.Err
		}
		cmd.Version = expected.Version
		if operation == ClaimOperation {
			if err := r.LockProfile(ctx, actor); err != nil {
				return nil, err
			}
		} else if operation != ReleaseOperation {
			return nil, contract.ErrInvalid
		}
		id, replayed, err := s.resolve(ctx, r, actor, operation, key, cmd)
		if err != nil {
			return nil, err
		}
		return assignmentResponse(ctx, r, actor, operation, cmd.CaseID, id, replayed)
	})
}

func (s ChangeAssignment) resolve(ctx context.Context, r AssignmentStore, actor value.ID, operation, key string, cmd AssignmentInput) (value.ID, bool, error) {
	var absent value.ID
	payload, err := json.Marshal(cmd)
	if err != nil {
		return absent, false, err
	}
	at, err := r.Clock(ctx)
	if err != nil {
		return absent, false, err
	}
	k := Request{ReceiptKey: ReceiptKey{Actor: actor, At: at, Key: s.Digest("case-assignment-key-v1", []byte(operation+"\x00"+key))}, Operation: operation}
	digest := s.Digest("case-assignment-command-v1", payload)
	replay, err := r.AssignmentReceipt(ctx, k)
	if err != nil {
		return absent, false, err
	}
	if replay != nil {
		if replay.CaseID != cmd.CaseID || !hmac.Equal(replay.Digest, digest) {
			return absent, true, contract.ErrKeyReused
		}
		_, err = r.LockCase(ctx, cmd.CaseID, false)
		return replay.AssignmentID, true, err
	}
	if operation == ClaimOperation {
		if err := r.LockPair(ctx, cmd.CaseID, actor); err != nil {
			return absent, false, err
		}
	}
	current, err := r.LockCase(ctx, cmd.CaseID, operation == ClaimOperation)
	if err != nil {
		return absent, false, err
	}
	at, err = r.Clock(ctx)
	if err != nil {
		return absent, false, err
	}
	state := domain.Case{Status: current.Status, Version: current.Version}
	listed := current.Listed
	store := r.Assignments(cmd.CaseID, at)
	var id domain.ID
	if operation == ClaimOperation {
		claim := Claim{
			Case: state, ExpectedVersion: cmd.Version, Responder: actor.Bytes,
			Listed: listed, ReportsEnabled: s.ReportsEnabled,
		}
		id, err = claim.Execute(ctx, store)
	} else {
		release := Release{
			Case: state, ExpectedVersion: cmd.Version, Actor: actor.Bytes,
			Listed: listed, Reason: cmd.Reason,
		}
		id, err = release.Execute(ctx, store)
	}
	if err != nil {
		return absent, false, caseDomainProblem(err)
	}

	assignment := value.ID{Bytes: id, Valid: true}
	err = r.SaveAssignment(ctx, k, AssignmentRecord{Receipt: Receipt{CaseID: cmd.CaseID, Digest: digest}, AssignmentID: assignment}, at.Add(requestTTL))
	return assignment, false, err
}

func assignmentResponse(
	ctx context.Context, r Views, actor value.ID, operation string, caseID, assignmentID value.ID, replayed bool,
) (model.Detail, error) {
	if operation == ClaimOperation {
		view, err := r.Participant(ctx, caseID, actor, assignmentID)
		if err == nil || !replayed || !errors.Is(err, contract.ErrNotFound) {
			return view, err
		}
	}
	view, err := r.Public(ctx, caseID)
	if err != nil {
		return nil, err
	}
	if view == nil {
		if operation == ClaimOperation {
			return nil, contract.ErrNotFound
		}
		return nil, nil
	}
	return view, nil
}
