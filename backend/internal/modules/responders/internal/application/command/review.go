package command

import (
	"context"
	"errors"

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	notifications "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type CheckArea func(ctx context.Context, proposal bool) error

// ValidateReview checks geography only when the decision would grant capabilities.
func ValidateReview(ctx context.Context, review domain.Review, check CheckArea) error {
	if err := review.Validate(); err != nil {
		return err
	}
	if review.Outcome != "approved" {
		return nil
	}
	return check(ctx, review.SelectedArea != nil)
}

type Reviews interface {
	Apply(context.Context, value.ID, contract.Decision, bool) (contract.Review, error)
	Lookup(ctx context.Context, review, applicant, actor value.ID) (contract.Review, error)
}

type Verification struct {
	Reviews Reviews
	Area    geo.AreaCheck
	Revoke  func(ctx context.Context, applicant, actor value.ID) error
	Notice  notifications.RecordResponderDecision
}

func (s Verification) Decide(ctx context.Context, app contract.Applicant, in contract.Decision) (contract.Review, error) {
	if !app.ID.Valid || !in.Actor.Valid || in.Actor == app.ID {
		return contract.Review{}, contract.ErrTransition
	}
	if in.Outcome != "approved" && (in.Selected != nil || in.Approved != nil) || in.Outcome == "approved" && len(in.Approved) == 0 {
		return contract.Review{}, contract.ErrCapability
	}
	rule := domain.Review{Status: app.Status, Outcome: in.Outcome, SelectedArea: in.Selected,
		ProposedArea: app.ProposalID.String(), HasCurrentArea: app.Current != nil, Requested: app.Requested, Approved: in.Approved}
	err := ValidateReview(ctx, rule, func(ctx context.Context, proposal bool) error {
		area := app.Current
		if proposal {
			area = app.Proposal
		}
		if area == nil {
			return domain.ErrArea
		}
		ok, err := s.Area(ctx, app.Region, geo.Point{Lat: area.Lat, Lon: area.Lon}, area.Radius)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrArea
		}
		return nil
	})
	switch {
	case errors.Is(err, domain.ErrTransition):
		return contract.Review{}, contract.ErrTransition
	case errors.Is(err, domain.ErrArea):
		return contract.Review{}, contract.ErrArea
	case errors.Is(err, domain.ErrCapability):
		return contract.Review{}, contract.ErrCapability
	case err != nil:
		return contract.Review{}, err
	}
	if in.Approved == nil {
		in.Approved = []string{}
	}
	clearProposal := in.Selected != nil || in.Outcome == "rejected"
	record, err := s.Reviews.Apply(ctx, app.ID, in, clearProposal)
	if err != nil {
		return contract.Review{}, err
	}
	if err := s.Revoke(ctx, app.ID, in.Actor); err != nil {
		return contract.Review{}, err
	}
	if err := s.Notice(ctx, notifications.ResponderDecisionNotice{
		ReviewID: record.ID, ApplicantID: app.ID, ReviewedAt: record.ReviewedAt,
	}); err != nil {
		return contract.Review{}, err
	}
	return record, nil
}

// Lookup reads only a receipt in the original applicant and reviewer scope.
func (s Verification) Lookup(ctx context.Context, review, applicant, actor value.ID) (contract.Review, error) {
	if !review.Valid || !applicant.Valid || !actor.Valid || actor == applicant {
		return contract.Review{}, contract.ErrTransition
	}
	return s.Reviews.Lookup(ctx, review, applicant, actor)
}
