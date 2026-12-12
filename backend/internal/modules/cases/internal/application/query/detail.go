package query

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/model"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type Reader interface {
	application.Accounts
	Grant(context.Context, value.ID, value.ID) (model.Grant, error)
	Participant(context.Context, value.ID, value.ID, value.ID) (model.ParticipantCase, error)
	Public(context.Context, value.ID) (*model.PublicCase, error)
	Participants(context.Context, value.ID, bool, Window) ([]model.ParticipantCase, error)
	Former(context.Context, value.ID, Window) ([]model.Former, error)
	Eligible(context.Context, value.ID, Window) ([]model.EligibleCase, error)
	Events(context.Context, value.ID, bool, int64, int) ([]Event, error)
	Duplicates(context.Context, DuplicateFilter, Distance, int) ([]Match, error)
}

type Window struct {
	CaseID value.ID
	Before model.Position
	Limit  int
}

type Cases struct {
	Work   application.Work[Reader]
	Cursor application.Cursor
}

// Detail checks the current grant before selecting a projection.
func (s Cases) Detail(ctx context.Context, creds identity.Credentials, id value.ID) (model.Detail, error) {
	return application.Execute(ctx, s.Work, creds, false, func(ctx context.Context, r Reader, actor value.ID) (model.Detail, error) {
		grant, err := r.Grant(ctx, id, actor)
		if errors.Is(err, contract.ErrNotFound) {
			former, err := FormerAssignment(ctx, r, id, actor)
			if err != nil {
				return nil, err
			}
			return former.Case, nil
		}
		if err != nil {
			return nil, err
		}
		if grant.Reporter {
			return r.Participant(ctx, id, actor, value.ID{})
		}
		if grant.AssignmentID.Valid {
			return r.Participant(ctx, id, actor, grant.AssignmentID)
		}
		if actor.Valid {
			rows, err := r.Eligible(ctx, actor, Window{CaseID: id, Limit: 1})
			if err != nil {
				return nil, err
			}
			if len(rows) == 1 {
				return rows[0], nil
			}
		}
		public, err := r.Public(ctx, id)
		if err == nil && public == nil {
			return nil, contract.ErrNotFound
		}
		return public, err
	})
}

type FormerReader interface {
	Former(context.Context, value.ID, Window) ([]model.Former, error)
}

func FormerAssignment(ctx context.Context, r FormerReader, id, actor value.ID) (model.Former, error) {
	if !actor.Valid {
		return model.Former{}, contract.ErrNotFound
	}
	rows, err := r.Former(ctx, actor, Window{CaseID: id, Limit: 1})
	if err != nil {
		return model.Former{}, err
	}
	if len(rows) == 0 {
		return model.Former{}, contract.ErrNotFound
	}
	return rows[0], nil
}
