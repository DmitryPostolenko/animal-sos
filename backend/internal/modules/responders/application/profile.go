package application

import (
	"context"
	"errors"

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type Contact struct {
	Type  string
	Value string
}

type Preferences struct {
	NewCasePush *bool
}

type Proposal struct {
	ID      value.ID
	Center  geo.Point
	RadiusM int32
}

type Profile struct {
	ID                    value.ID
	OrdinaryAccess        bool
	VerificationStatus    string
	DisplayName           *string
	OrganizationName      *string
	Contact               *Contact
	RegionID              value.ID
	AreaCenter            *geo.Point
	RadiusM               *int32
	AnimalTypes           []string
	RequestedCapabilities []string
	ApprovedCapabilities  []string
	Availability          string
	Preferences           Preferences
	RequestedArea         *Proposal
}

type Reader interface {
	Account(context.Context, identity.Credentials) (value.ID, error)
	Profile(context.Context, value.ID) (*Profile, error)
}

type Work[S Reader] func(context.Context, func(context.Context, S) error) error

var (
	ErrInvalid  = errors.New("invalid responder input")
	ErrArea     = errors.New("outside enabled area")
	ErrReused   = errors.New("different responder request")
	ErrConflict = errors.New("conflicting profile update")
	ErrBusy     = errors.New("request in progress")
)

// Execute always returns the current authorized profile, including on replay.
func Execute[S Reader](ctx context.Context, work Work[S], credentials identity.Credentials, update func(context.Context, S, value.ID) error) (Profile, error) {
	var result Profile
	err := work(ctx, func(ctx context.Context, r S) error {
		actor, err := r.Account(ctx, credentials)
		if err != nil {
			return err
		}
		if !actor.Valid {
			return identity.ErrRequired
		}
		if update != nil {
			if err = update(ctx, r, actor); err != nil {
				return err
			}
		}
		profile, err := r.Profile(ctx, actor)
		if err != nil {
			return err
		}
		if profile == nil {
			result = Profile{ID: actor, VerificationStatus: "not_applied", Availability: "paused", AnimalTypes: []string{}, RequestedCapabilities: []string{}, ApprovedCapabilities: []string{}, Preferences: Preferences{NewCasePush: new(false)}}
		} else {
			result = *profile
			result.OrdinaryAccess = result.OrdinaryAccess && result.VerificationStatus != "suspended"
		}
		return nil
	})
	if err != nil {
		return Profile{}, err
	}
	return result, nil
}
