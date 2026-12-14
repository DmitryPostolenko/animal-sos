package domain

import (
	"errors"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

func TestRegionalContactRevision(t *testing.T) {
	verified := time.Unix(100, 0)
	expires := time.Unix(200, 0)
	name, number, changed, demo := "Help", "+10000000000", "New name", "dEmO fixture"
	original := RegionalContact{
		ID:           value.ParseID("12345678-1234-4234-8234-123456789abc"),
		Details:      ContactDetails{IndividualName: &name, Phone: &number},
		Verification: ContactVerification{VerifiedAt: verified, ExpiresAt: expires},
	}
	for _, tc := range []struct {
		name                                     string
		edit                                     func(*ContactDetails, *ContactVerification)
		explicitExpiry, invalid, wasDemo, isDemo bool
	}{
		{name: "no-op does not require re-verification"},
		{name: "same text at different address is a no-op", edit: func(d *ContactDetails, _ *ContactVerification) { copy := name; d.IndividualName = &copy }},
		{name: "changed details require verification", edit: func(d *ContactDetails, _ *ContactVerification) { d.IndividualName = &changed }, invalid: true},
		{name: "new verification requires explicit expiry", edit: func(_ *ContactDetails, v *ContactVerification) { v.VerifiedAt = verified.Add(time.Second) }, invalid: true},
		{name: "expiry alone cannot replace verification", edit: func(_ *ContactDetails, v *ContactVerification) { v.ExpiresAt = expires.Add(time.Second) }, explicitExpiry: true, invalid: true},
		{name: "update with later verification", edit: func(d *ContactDetails, v *ContactVerification) {
			d.IndividualName = &changed
			v.VerifiedAt = verified.Add(time.Second)
		}, explicitExpiry: true},
		{name: "last identifying name cannot be cleared", edit: func(d *ContactDetails, _ *ContactVerification) { d.IndividualName = nil }, invalid: true},
		{name: "last contact method cannot be cleared", edit: func(d *ContactDetails, _ *ContactVerification) { d.Phone = nil }, invalid: true},
		{name: "expiry must be strictly after verification", edit: func(_ *ContactDetails, v *ContactVerification) { v.ExpiresAt = v.VerifiedAt }, invalid: true},
		{name: "demo prefix is case insensitive", edit: func(d *ContactDetails, v *ContactVerification) {
			d.IndividualName = &demo
			v.VerifiedAt = verified.Add(time.Second)
		}, explicitExpiry: true, isDemo: true},
		{name: "renaming cannot clear demo", edit: func(d *ContactDetails, v *ContactVerification) {
			d.IndividualName = &changed
			v.VerifiedAt = verified.Add(time.Second)
		}, explicitExpiry: true, wasDemo: true, isDemo: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := original
			before.IsDemo = tc.wasDemo
			details, verification := before.Details, before.Verification
			if tc.edit != nil {
				tc.edit(&details, &verification)
			}
			next, err := before.Revise(details, verification, tc.explicitExpiry)
			if tc.invalid {
				if !errors.Is(err, ErrInvalidContactChange) {
					t.Fatalf("expected invalid contact change: %v", err)
				}
				return
			}
			if err != nil || next.ID != before.ID || next.IsDemo != tc.isDemo || next.Verification != verification {
				t.Fatalf("revision lost identity, verification or demo state: %v", err)
			}
		})
	}
	if err := original.CheckVerificationAt(verified); err != nil {
		t.Fatal("equal database time rejected", err)
	}
	if !errors.Is(original.CheckVerificationAt(verified.Add(-time.Microsecond)), ErrInvalidContactChange) {
		t.Fatal("future verification was accepted")
	}
}
