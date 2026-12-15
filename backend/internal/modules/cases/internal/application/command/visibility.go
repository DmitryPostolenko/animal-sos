package command

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type VisibilitySnapshot struct {
	Visibility, State, Animal, Situation string
	Exact                                geo.Point
}

type VisibilityUpdate struct {
	ID                value.ID
	Visibility, State string
	At                time.Time
	Relisted          bool
}

type VisibilityStore interface {
	ReadCaseModeration(context.Context, value.ID) (VisibilitySnapshot, error)
	Assignment(context.Context, value.ID) (value.ID, error)
	Clock(context.Context) (time.Time, error)
	ModerateCase(context.Context, VisibilityUpdate) error
	ChangeVisibility(context.Context, value.ID, *geo.Point) error
	RecordModeration(context.Context, value.ID, value.ID, time.Time) (value.ID, error)
	Handoff(context.Context, value.ID) error
	Dispatch(context.Context, value.ID, time.Time) error
}

type Visibility struct {
	Store       VisibilityStore
	Policy      contract.VisibilityPolicy
	PublicPoint func(context.Context, value.ID, geo.Point) (*geo.Point, error)
	Revoker     contract.Revoker
}

func (s Visibility) Apply(ctx context.Context, change contract.StaffVisibilityChange) error {
	item, actor := change.Case, change.Actor
	current, err := s.Store.ReadCaseModeration(ctx, item.ID)
	if err != nil {
		return err
	}
	nextVisibility, nextState, ok := s.Policy(current.State, current.Situation, change.Action)
	if !ok {
		return contract.ErrVisibilityNotAllowed
	}
	if nextVisibility == current.Visibility && nextState == current.State {
		return nil
	}

	assignment, err := s.Store.Assignment(ctx, item.ID)
	if err != nil && !errors.Is(err, value.ErrMissing) {
		return err
	}
	hidden := nextVisibility == "hidden"
	release := hidden && assignment.Valid
	if item.Version == contract.MaxVersion || (release && item.Version == contract.MaxVersion-1) {
		return contract.ErrVisibilityNotAllowed
	}
	var publicPoint *geo.Point
	if !omitsPublicPoint(nextVisibility, current.Animal) {
		publicPoint, err = s.PublicPoint(ctx, item.RegionID, current.Exact)
		if err != nil {
			return err
		}
	}
	at, err := s.Store.Clock(ctx)
	if err != nil {
		return err
	}
	if release {
		if err := s.Revoker.Revoke(ctx, item.ID, assignment, actor, contract.VisibilityModerated, at); err != nil {
			return err
		}
	}
	relisted := nextVisibility == "listed" && current.Visibility != "listed" && item.Status == "open"
	if err := s.Store.ModerateCase(ctx, VisibilityUpdate{
		ID: item.ID, Visibility: nextVisibility, State: nextState, At: at, Relisted: relisted,
	}); err != nil {
		return err
	}
	if err := s.Store.ChangeVisibility(ctx, item.ID, publicPoint); err != nil {
		return err
	}
	event, err := s.Store.RecordModeration(ctx, item.ID, actor, at)
	if err != nil {
		return err
	}
	if hidden && (item.Status == "open" || release) {
		return s.Store.Handoff(ctx, item.ID)
	}
	if relisted {
		return s.Store.Dispatch(ctx, event, at)
	}
	return nil
}
