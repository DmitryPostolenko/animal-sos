package command

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type Parent struct {
	ID, Family value.ID
	Grant      domain.Refresh
}

type RotationStore interface {
	application.Accounts
	SessionWriter
	FamilyRevoker
	RefreshOwner(context.Context, []byte) (value.ID, error)
	LockRefresh(context.Context, []byte) (Parent, error)
	KeyUsed(context.Context, value.ID, []byte, time.Time) (bool, error)
	Consume(context.Context, value.ID, []byte, time.Time) error
	SaveReplay(context.Context, Binding, []byte, time.Time) error
	Replay(context.Context, value.ID, time.Time) (*Replay, error)
}

type Refresh struct {
	Work   application.Work[RotationStore]
	Now    application.Clock
	Digest application.Digest
	Token  Token
	Cipher Cipher
}

func (s Refresh) Execute(ctx context.Context, token, key string) (SessionPair, error) {
	digest := application.TokenDigest(token)
	attempt := s.Digest("refresh-attempt", []byte(key))
	return application.Execute(ctx, s.Work, func(ctx context.Context, r RotationStore) (SessionPair, error) {
		owner, err := r.RefreshOwner(ctx, digest)
		if err != nil {
			return SessionPair{}, err
		}
		if !owner.Valid {
			return SessionPair{}, contract.ErrRefresh
		}
		// Logout-all and account changes use the same account-before-family order.
		account, err := r.LockAccount(ctx, owner)
		if err != nil {
			return SessionPair{}, err
		}
		if account.ID != owner || account.Status != "active" {
			return SessionPair{}, contract.ErrRefresh
		}
		parent, err := r.LockRefresh(ctx, digest)
		if err != nil {
			return SessionPair{}, err
		}
		if !parent.ID.Valid {
			return SessionPair{}, contract.ErrRefresh
		}
		at := s.Now()
		binding := Binding{Family: parent.Family, Parent: parent.ID, Attempt: attempt}
		switch parent.Grant.Decide(at, attempt) {
		case domain.Rotate:
			return s.rotate(ctx, r, binding, at)
		case domain.Replay:
			replay, err := r.Replay(ctx, parent.ID, at)
			if err != nil {
				return SessionPair{}, err
			}
			if replay == nil {
				return SessionPair{}, contract.ErrRefresh
			}
			binding.Child = replay.Child
			return s.Cipher.Open(replay.Ciphertext, binding)
		case domain.Revoke:
			if err = r.Revoke(ctx, parent.Family, at); err != nil {
				return SessionPair{}, err
			}
		}
		return SessionPair{}, contract.ErrRefresh
	})
}

func (s Refresh) rotate(ctx context.Context, r RotationStore, b Binding, at time.Time) (SessionPair, error) {
	used, err := r.KeyUsed(ctx, b.Family, b.Attempt, at)
	if err != nil {
		return SessionPair{}, err
	}
	if used {
		return SessionPair{}, contract.ErrKeyUsed
	}
	if err = r.Consume(ctx, b.Parent, b.Attempt, at); err != nil {
		return SessionPair{}, err
	}
	pair, id, err := s.Token.issue(ctx, r, b.Family, at)
	if err != nil {
		return SessionPair{}, err
	}
	b.Child = id
	ciphertext, err := s.Cipher.Seal(pair, b)
	if err != nil {
		return SessionPair{}, err
	}
	return pair, r.SaveReplay(ctx, b, ciphertext, at.Add(replayTTL))
}
