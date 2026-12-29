package command

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

func applyEdit(ctx context.Context, r EditStore, id, author value.ID, current Editable, patch Patch, at time.Time) error {
	var assignment ContactGrant
	var err error
	if current.Status != "open" {
		assignment, err = r.PatchAssignment(ctx, id)
		if err != nil {
			return err
		}
		if patch.AnimalType != nil || patch.Situation != nil || patch.Urgency != nil || patch.ObservedAt != nil {
			return contract.ErrInvalid
		}
		if contact := patch.ContactSharing; contact != nil && contact.ShareWithAssignee && contact.AssignmentID != assignment.ID {
			return contract.ErrAssignmentChanged
		}
	}
	update := current
	if patch.AnimalType != nil {
		update.AnimalType = *patch.AnimalType
	}
	if patch.Situation != nil {
		update.Situation = *patch.Situation
	}
	if patch.Observations != nil {
		update.Observations = *patch.Observations
	}
	if patch.Urgency != nil {
		update.Urgency = *patch.Urgency
	}
	if patch.ObservedAt != nil {
		update.ObservedAt = patch.ObservedAt.Truncate(time.Microsecond)
	}
	// A reporter's edit may make a case more private. Only moderation can relist it.
	if update.Situation == "suspected_cruelty" && update.Visibility == "listed" {
		update.Visibility = "restricted"
	}
	classificationChanged := update.AnimalType != current.AnimalType ||
		update.Situation != current.Situation || update.Visibility != current.Visibility

	moved, err := editLocation(ctx, r, id, update, patch, classificationChanged, at)
	if err != nil {
		return err
	}
	reevaluate := moved || classificationChanged || update.Urgency != current.Urgency ||
		!update.ObservedAt.Equal(current.ObservedAt) || !slices.Equal(update.Observations, current.Observations)
	if err := r.UpdateCase(ctx, id, update, reevaluate, at); err != nil {
		return err
	}
	if assignment.ID.Valid {
		// Staff locks the profile before the case. Avoid a reverse lock dependency.
		matches, err := r.StillEligible(ctx, id, assignment.ResponderID)
		if err != nil {
			return err
		}
		withdrawal := current.Visibility == "restricted" && patch.clearsPhoneOnly()
		if !matches && !withdrawal {
			return contract.ErrReassignmentRequired
		}
		if patch.ContactSharing != nil {
			if err := r.SetSharing(ctx, assignment.ID, patch.ContactSharing.ShareWithAssignee); err != nil {
				return err
			}
		}
	}
	if err := r.UpdateDetails(ctx, id, patch); err != nil {
		return err
	}
	event := EditEvent{ID: id, Author: author, Assignment: assignment.ID, At: at, Type: "case_updated", Dispatch: reevaluate}
	if moved {
		event.Type = "location_updated"
		if assignment.ID.Valid {
			event.Dispatch = false
			event.Notice = "case_location_changed"
		}
	}
	return r.RecordEdit(ctx, event)
}

// A reporter can withdraw the number while the assignee has lost access.
// The exception must not carry a replacement number, consent or another edit.
func (p Patch) clearsPhoneOnly() bool {
	return p.ContactSharing != nil && *p.ContactSharing == (ContactPatch{}) &&
		p == (Patch{ContactSharing: p.ContactSharing})
}

func editLocation(ctx context.Context, r EditStore, id value.ID, update Editable, patch Patch, classificationChanged bool, at time.Time) (bool, error) {
	if patch.Location == nil && patch.PrivateLandmark == nil && !classificationChanged {
		return false, nil
	}
	change := PointChange{Location: patch.Location, Landmark: patch.PrivateLandmark, Reproject: patch.Location != nil || classificationChanged}
	moved := false
	if change.Reproject {
		point, err := r.PatchPoint(ctx, id)
		if err != nil {
			return false, err
		}
		if patch.Location != nil {
			moved = point != patch.Location.Point
			point = patch.Location.Point
			if _, err := r.Coverage().Region(ctx, point, update.RegionID); err != nil {
				if errors.Is(err, geo.ErrOutsideCoverage) {
					return false, contract.ErrOutsideCoverage
				}
				return false, err
			}
		}
		sensitive := omitsPublicPoint(update.Visibility, update.AnimalType)
		change.Public, err = r.Coverage().PublicPoint(ctx, update.RegionID, point, sensitive)
		if err != nil {
			return false, err
		}
		change.ClearPublicArea = moved || sensitive
	}
	return moved, r.UpdateLocation(ctx, id, change, at)
}
