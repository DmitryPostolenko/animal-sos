package command

import (
	"context"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/internal/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// Staff consumes email proof and reserves factor attempts inside the staff transaction.
type Staff struct {
	Proofs Proofs
	Store  ProofStore
}

func (s Staff) Verify(ctx context.Context, id value.ID, code, ip string) (string, error) {
	if err := s.Proofs.verification(ctx, s.Store, ip, value.ID{}); err != nil {
		return "", err
	}
	stored, err := s.Proofs.check(ctx, s.Store, id, code, staff)
	if err != nil {
		return "", err
	}
	if err = s.Store.ConsumeChallenge(ctx, id, s.Proofs.Now()); err != nil {
		return "", err
	}
	return stored.Email, nil
}

func (s Staff) ReserveFactor(ctx context.Context, account, session value.ID) error {
	_, err := s.Proofs.reserve(ctx, s.Store, []scope{
		{key: s.Proofs.Digest("staff-factor-account", account.Bytes[:]), limit: 30},
		{key: s.Proofs.Digest("staff-factor-session", session.Bytes[:]), limit: 10},
	})
	return err
}

type DeletionStore interface {
	ProofStore
	query.AccessReader
	RateDevice(context.Context, []byte) (value.ID, error)
	ProofOwner(context.Context, value.ID, string, value.ID) (value.ID, error)
}

type Deletion struct {
	Proofs Proofs
	Store  DeletionStore
}

// Verify runs before erasure in the same transaction. Preserve rate-before-account lock order.
func (s Deletion) Verify(ctx context.Context, in contract.Erasure, id value.ID, code string) (value.ID, error) {
	var none value.ID
	if in.Mobile {
		token := in.Credentials.Token()
		if token == "" {
			return none, contract.ErrRequired
		}
		device, err := s.Store.RateDevice(ctx, application.TokenDigest(token))
		if err != nil {
			return none, err
		}
		if device.Valid {
			in.Device = device
		}
	}
	if err := s.Proofs.verification(ctx, s.Store, in.IP, in.Device); err != nil {
		return none, err
	}
	purpose := deletionWeb
	var expected value.ID
	if in.Mobile {
		grant, err := (query.Access{Reader: s.Store, Now: s.Proofs.Now}).Session(ctx, in.Credentials)
		if err != nil {
			return none, err
		}
		expected, purpose = grant.Account, deletionMobile
	}
	owner, err := s.Store.ProofOwner(ctx, id, purpose, expected)
	if err != nil {
		return none, err
	}
	if !owner.Valid {
		return none, contract.ErrChallenge
	}
	if _, err = s.Proofs.check(ctx, s.Store, id, code, purpose); err != nil {
		return none, err
	}
	if err = s.Store.ConsumeChallenge(ctx, id, s.Proofs.Now()); err != nil {
		return none, err
	}
	return owner, nil
}
