package application

import (
	"context"
	"errors"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

var (
	ErrMissing = errors.New("conversation unavailable")
	ErrChanged = errors.New("assignment changed")
	ErrBusy    = errors.New("conversation busy")
)

type Grant struct {
	Reporter                  bool
	AssignmentID, ResponderID value.ID
	Revision                  int64
}

type Access interface {
	Account(context.Context, identity.Credentials) (value.ID, error)
	Grant(ctx context.Context, id, actor value.ID) (Grant, error)
}

type Work[T Access] func(context.Context, func(context.Context, T) error) error

func Current(ctx context.Context, r Access, id, actor value.ID) (Grant, error) {
	grant, err := r.Grant(ctx, id, actor)
	if err != nil {
		return Grant{}, err
	}
	if !actor.Valid || (!grant.Reporter && (actor != grant.ResponderID || !grant.AssignmentID.Valid)) {
		return Grant{}, ErrMissing
	}
	return grant, nil
}
