package query

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type AccessReader interface {
	application.Accounts
	AccessOwner(context.Context, []byte) (value.ID, error)
	CurrentFamily(context.Context, []byte, time.Time) (value.ID, error)
	ActiveDevice(context.Context, value.ID, value.ID) (value.ID, error)
}

type Access struct {
	Reader AccessReader
	Now    application.Clock
}

func (s Access) Account(ctx context.Context, c contract.Credentials) (value.ID, error) {
	result, err := s.Session(ctx, c)
	return result.Account, err
}

func (s Access) Session(ctx context.Context, c contract.Credentials) (contract.Session, error) {
	return s.Check(ctx, c.Token())
}

// Check serializes a private mutation with account changes and revocation.
func (s Access) Check(ctx context.Context, token string) (contract.Session, error) {
	var none contract.Session
	if token == "" {
		return none, contract.ErrRequired
	}
	digest := application.TokenDigest(token)
	owner, err := s.Reader.AccessOwner(ctx, digest)
	if err != nil {
		return none, err
	}
	if !owner.Valid {
		return none, contract.ErrRequired
	}
	account, err := s.Reader.LockAccount(ctx, owner)
	if err != nil {
		return none, err
	}
	if account.ID != owner || account.Status != "active" {
		return none, contract.ErrRequired
	}
	family, err := s.Reader.CurrentFamily(ctx, digest, s.Now())
	if err != nil {
		return none, err
	}
	if !family.Valid {
		return none, contract.ErrRequired
	}
	return contract.Session{Account: owner, Family: family}, nil
}

func (s Access) Installation(ctx context.Context, c contract.Credentials) (contract.Session, error) {
	grant, err := s.Session(ctx, c)
	if err != nil {
		return contract.Session{}, err
	}
	grant.Device, err = s.Reader.ActiveDevice(ctx, grant.Account, grant.Family)
	if err != nil {
		return contract.Session{}, err
	}
	return grant, nil
}

type Authenticate struct {
	Work application.Work[AccessReader]
	Now  application.Clock
}

func (s Authenticate) Execute(ctx context.Context, c contract.Credentials) (value.ID, error) {
	return application.Execute(ctx, s.Work, func(ctx context.Context, r AccessReader) (value.ID, error) {
		return (Access{Reader: r, Now: s.Now}).Account(ctx, c)
	})
}
