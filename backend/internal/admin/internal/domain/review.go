package domain

import (
	"errors"
	"slices"
)

var (
	ErrTransition = errors.New("review transition denied")
	ErrArea       = errors.New("review area changed")
	ErrCapability = errors.New("capability not requested")
)

type Review struct {
	Status, Outcome     string
	SelectedArea        *string
	ProposedArea        string
	HasCurrentArea      bool
	Requested, Approved []string
}

func (r Review) Validate() error {
	switch r.Outcome {
	case "rejected":
		if r.Status != "pending_review" {
			return ErrTransition
		}
	case "suspended":
		if r.Status != "approved" {
			return ErrTransition
		}
	case "approved":
		if !slices.Contains([]string{"pending_review", "approved", "suspended"}, r.Status) {
			return ErrTransition
		}
		if r.SelectedArea != nil {
			if r.ProposedArea == "" || r.ProposedArea != *r.SelectedArea {
				return ErrArea
			}
		} else if r.Status == "pending_review" || !r.HasCurrentArea {
			return ErrArea
		}
		for _, capability := range r.Approved {
			if !slices.Contains(r.Requested, capability) {
				return ErrCapability
			}
		}
	default:
		return ErrTransition
	}
	return nil
}
