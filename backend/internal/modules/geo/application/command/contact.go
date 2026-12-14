package command

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/domain"
)

// ContactStore uses the same transaction as the staff lock, replay and audit.
type ContactStore interface {
	ContactTime(context.Context) (time.Time, error)
	InsertContact(context.Context, domain.RegionalContact) (contract.ContactRecord, error)
	UpdateContact(context.Context, domain.RegionalContact) (contract.ContactRecord, error)
}

// ContactChanges applies the business rules to an authorized contact or region.
type ContactChanges struct{ Store ContactStore }

func (s ContactChanges) Save(ctx context.Context, current contract.ContactRecord, change contract.ContactChange) (contract.ContactRecord, error) {
	before := domain.RegionalContact{
		ID: current.ID, RegionID: current.RegionID, IsDemo: current.IsDemo,
		Details: domain.ContactDetails{
			Category: current.Category, Capabilities: current.Capabilities,
			OrganizationName: current.OrganizationName, IndividualName: current.IndividualName,
			Phone: current.Phone, URL: current.URL, Hours: contactIntervals(current.Hours),
		},
		Verification: domain.ContactVerification{VerifiedAt: current.VerifiedAt, ExpiresAt: current.ExpiresAt},
	}
	details, verification := before.Details, before.Verification
	if change.Category != nil {
		details.Category = *change.Category
	}
	if change.Capabilities != nil {
		details.Capabilities = *change.Capabilities
	}
	if change.Hours != nil {
		details.Hours = contactIntervals(*change.Hours)
	}
	if change.OrganizationName.Present {
		details.OrganizationName = change.OrganizationName.Value
	}
	if change.IndividualName.Present {
		details.IndividualName = change.IndividualName.Value
	}
	if change.Phone.Present {
		details.Phone = change.Phone.Value
	}
	if change.URL.Present {
		details.URL = change.URL.Value
	}
	if change.VerifiedAt != nil {
		verification.VerifiedAt = *change.VerifiedAt
	}
	if change.ExpiresAt != nil {
		verification.ExpiresAt = *change.ExpiresAt
	}
	next, err := before.Revise(details, verification, change.ExpiresAt != nil)
	if err != nil {
		return current, contract.ErrInvalidContactChange
	}
	now, err := s.Store.ContactTime(ctx)
	if err != nil {
		return current, err
	}
	if err := next.CheckVerificationAt(now); err != nil {
		return current, contract.ErrInvalidContactChange
	}
	if next.ID.Valid {
		return s.Store.UpdateContact(ctx, next)
	}
	return s.Store.InsertContact(ctx, next)
}

func contactIntervals(hours contract.Hours) []domain.ContactInterval {
	if hours == nil {
		return nil
	}
	intervals := make([]domain.ContactInterval, len(hours))
	for i, interval := range hours {
		intervals[i] = domain.ContactInterval(interval)
	}
	return intervals
}
