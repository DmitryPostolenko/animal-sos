package command

import (
	"context"

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

func validateArea(ctx context.Context, r Store, id value.ID, center *geo.Point, radius int32) error {
	if center == nil {
		return application.ErrInvalid
	}
	valid, err := r.Area(ctx, id, *center, radius)
	if err != nil {
		return err
	}
	if !valid {
		return application.ErrArea
	}
	return nil
}

func (in Submission) apply(ctx context.Context, r Store, actor value.ID, current *State) error {
	if current != nil {
		if current.Status != "not_applied" && current.Status != "rejected" {
			return application.ErrConflict
		}
		if current.Ordinary && current.Region != in.RegionID {
			return application.ErrArea
		}
	}
	if err := validateArea(ctx, r, in.RegionID, in.AreaCenter, in.RadiusM); err != nil {
		return err
	}
	return r.Submit(ctx, actor, in)
}

func (in Patch) apply(ctx context.Context, r Store, actor value.ID, current *State) error {
	if current == nil {
		return application.ErrConflict
	}
	mayPropose := current.Status == "pending_review" || current.Status == "approved"
	ordinary := current.Ordinary && current.Status != "suspended"
	if !mayPropose && (!ordinary || in.AreaCenter != nil) {
		return application.ErrConflict
	}
	if (in.AreaCenter == nil) != (in.RadiusM == nil) || in.Preferences != nil && in.Preferences.NewCasePush == nil {
		return application.ErrInvalid
	}
	if in.AreaCenter != nil {
		if err := validateArea(ctx, r, current.Region, in.AreaCenter, *in.RadiusM); err != nil {
			return err
		}
	}
	return r.Update(ctx, actor, in)
}

func (in Onboarding) apply(ctx context.Context, r Store, actor value.ID, current *State) error {
	status := ""
	if current != nil {
		status = current.Status
	}
	enrollment := domain.Enrollment{Intent: in.Intent, HasArea: in.AreaCenter != nil, Availability: in.Availability}
	var err error
	switch enrollment.Decide(current != nil, status) {
	case domain.AreaRequired:
		return application.ErrInvalid
	case domain.AreaConflict:
		return application.ErrConflict
	case domain.Enroll:
		if in.RadiusM == nil || in.Availability == nil {
			return application.ErrInvalid
		}
		if err = validateArea(ctx, r, in.RegionID, in.AreaCenter, *in.RadiusM); err != nil {
			return err
		}
		err = r.Enroll(ctx, actor, in)
	case domain.Pause:
		paused := "paused"
		err = r.Update(ctx, actor, Patch{Availability: &paused})
	case domain.Update:
		err = r.Update(ctx, actor, Patch{Availability: in.Availability})
	}
	if err != nil {
		return err
	}
	return r.Intent(ctx, actor, in.Intent)
}
