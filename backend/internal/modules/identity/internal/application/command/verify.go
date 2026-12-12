package command

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type StoredProof struct {
	Email, Locale string
	Proof         domain.Proof
}

type ProofStore interface {
	RateStore
	LockChallenge(context.Context, value.ID, string) (*StoredProof, error)
	CountFailure(context.Context, value.ID) error
	ConsumeChallenge(context.Context, value.ID, time.Time) error
}

func (s Proofs) check(ctx context.Context, r ProofStore, id value.ID, code, purpose string) (StoredProof, error) {
	stored, err := r.LockChallenge(ctx, id, purpose)
	if err != nil {
		return StoredProof{}, err
	}
	if stored == nil || !stored.Proof.Available(s.Now()) {
		return StoredProof{}, contract.ErrChallenge
	}
	if !stored.Proof.Matches(s.Digest("otp", id.Bytes[:], []byte(code))) {
		if err = r.CountFailure(ctx, id); err != nil {
			return StoredProof{}, err
		}
		return StoredProof{}, contract.ErrChallenge
	}
	return *stored, nil
}

type LoginStore interface {
	ProofStore
	SessionWriter
	Documents
	FindOrCreate(context.Context, string, string) (application.Account, error)
	CreateFamily(context.Context, value.ID, value.ID) (value.ID, error)
}

type Verify struct {
	Work     application.Work[LoginStore]
	Proofs   Proofs
	Token    Token
	Versions application.Versions
}

type Login struct {
	ID, DeviceID                       value.ID
	Code, TermsVersion, PrivacyVersion string
}

func (s Verify) Execute(ctx context.Context, input Login, ip string) (SessionPair, error) {
	return application.Execute(ctx, s.Work, func(ctx context.Context, r LoginStore) (SessionPair, error) {
		var none SessionPair
		if err := s.Proofs.verification(ctx, r, ip, input.DeviceID); err != nil {
			return none, err
		}
		stored, err := s.Proofs.check(ctx, r, input.ID, input.Code, mobile)
		if err != nil {
			return none, err
		}
		at := s.Proofs.Now()
		if err = s.Versions.Check(application.Versions{Terms: input.TermsVersion, Privacy: input.PrivacyVersion}); err != nil {
			return none, err
		}
		if err = r.ConsumeChallenge(ctx, input.ID, at); err != nil {
			return none, err
		}
		account, err := r.FindOrCreate(ctx, stored.Email, stored.Locale)
		if err != nil {
			return none, err
		}
		if account.Status != "active" {
			return none, contract.ErrChallenge
		}
		if err = r.Accept(ctx, account.ID, s.Versions, at); err != nil {
			return none, err
		}
		family, err := r.CreateFamily(ctx, account.ID, input.DeviceID)
		if err != nil {
			return none, err
		}
		pair, _, err := s.Token.issue(ctx, r, family, s.Proofs.Now())
		return pair, err
	})
}
