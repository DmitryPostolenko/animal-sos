package domain

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

var ErrInvalidContactChange = errors.New("invalid regional contact change")

type ContactInterval struct {
	DayOfWeek int
	OpensAt   string
	ClosesAt  string
}

type ContactDetails struct {
	Category         string
	Capabilities     []string
	OrganizationName *string
	IndividualName   *string
	Phone            *string
	URL              *string
	Hours            []ContactInterval
}

type ContactVerification struct {
	VerifiedAt time.Time
	ExpiresAt  time.Time
}

type RegionalContact struct {
	ID           value.ID
	RegionID     value.ID
	Details      ContactDetails
	Verification ContactVerification
	IsDemo       bool
}

// Revise applies the proposed state without changing identity. Existing
// contacts require newer verification and an explicit expiry when details or
// verification change.
func (c RegionalContact) Revise(details ContactDetails, verification ContactVerification, expirySupplied bool) (RegionalContact, error) {
	if (details.IndividualName == nil && details.OrganizationName == nil) ||
		(details.Phone == nil && details.URL == nil) || !verification.ExpiresAt.After(verification.VerifiedAt) {
		return RegionalContact{}, ErrInvalidContactChange
	}
	verificationChanged := !verification.VerifiedAt.Equal(c.Verification.VerifiedAt) ||
		!verification.ExpiresAt.Equal(c.Verification.ExpiresAt)
	if c.ID.Valid && (details.changedFrom(c.Details) || verificationChanged) &&
		(!verification.VerifiedAt.After(c.Verification.VerifiedAt) || !expirySupplied) {
		return RegionalContact{}, ErrInvalidContactChange
	}
	c.Details, c.Verification = details, verification
	c.IsDemo = c.IsDemo || demoContactName(details.IndividualName) || demoContactName(details.OrganizationName)
	return c, nil
}

func (c RegionalContact) CheckVerificationAt(now time.Time) error {
	if c.Verification.VerifiedAt.After(now) {
		return ErrInvalidContactChange
	}
	return nil
}

func (d ContactDetails) changedFrom(other ContactDetails) bool {
	return d.Category != other.Category || !slices.Equal(d.Capabilities, other.Capabilities) ||
		!slices.Equal(d.Hours, other.Hours) || !equalText(d.OrganizationName, other.OrganizationName) ||
		!equalText(d.IndividualName, other.IndividualName) || !equalText(d.Phone, other.Phone) ||
		!equalText(d.URL, other.URL)
}

func equalText(a, b *string) bool {
	return a == b || (a != nil && b != nil && *a == *b)
}

func demoContactName(name *string) bool {
	return name != nil && strings.HasPrefix(strings.ToUpper(*name), "DEMO")
}
