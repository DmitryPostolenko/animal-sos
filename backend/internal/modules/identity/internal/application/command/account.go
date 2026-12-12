package command

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/internal/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type Documents interface {
	Accept(context.Context, value.ID, application.Versions, time.Time) error
}

type FamilyRevoker interface {
	Revoke(context.Context, value.ID, time.Time) error
}

type AccountStore interface {
	query.AccessReader
	Documents
	FamilyRevoker
	RevokeAll(context.Context, value.ID, time.Time) error
	UpdateProfile(context.Context, value.ID, application.ProfilePatch) (application.Profile, error)
}

type Account struct {
	Work     application.Work[AccountStore]
	Now      application.Clock
	Versions application.Versions
}

func (s Account) Logout(ctx context.Context, token string, all bool) error {
	return s.Work(ctx, func(ctx context.Context, r AccountStore) error {
		grant, err := (query.Access{Reader: r, Now: s.Now}).Check(ctx, token)
		if err != nil {
			return err
		}
		if all {
			return r.RevokeAll(ctx, grant.Account, s.Now())
		}
		return r.Revoke(ctx, grant.Family, s.Now())
	})
}

func (s Account) Update(ctx context.Context, token string, patch application.ProfilePatch) (application.Profile, error) {
	return application.Execute(ctx, s.Work, func(ctx context.Context, r AccountStore) (application.Profile, error) {
		grant, err := (query.Access{Reader: r, Now: s.Now}).Check(ctx, token)
		if err != nil {
			return application.Profile{}, err
		}
		return r.UpdateProfile(ctx, grant.Account, patch)
	})
}

func (s Account) Accept(ctx context.Context, c contract.Credentials, terms, privacy string) error {
	return s.Work(ctx, func(ctx context.Context, r AccountStore) error {
		grant, err := (query.Access{Reader: r, Now: s.Now}).Session(ctx, c)
		if err != nil {
			return err
		}
		if err = s.Versions.Check(application.Versions{Terms: terms, Privacy: privacy}); err != nil {
			return err
		}
		return r.Accept(ctx, grant.Account, s.Versions, s.Now())
	})
}
