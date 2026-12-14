package command

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type contactStoreProbe struct {
	databaseNow time.Time
	clockErr    error
	calls       string
	written     domain.RegionalContact
}

func (p *contactStoreProbe) ContactTime(context.Context) (time.Time, error) {
	p.calls += " clock"
	return p.databaseNow, p.clockErr
}

func (p *contactStoreProbe) InsertContact(_ context.Context, c domain.RegionalContact) (contract.ContactRecord, error) {
	p.calls += " insert"
	p.written = c
	return contract.ContactRecord{}, nil
}

func (p *contactStoreProbe) UpdateContact(_ context.Context, c domain.RegionalContact) (contract.ContactRecord, error) {
	p.calls += " update"
	p.written = c
	return contract.ContactRecord{}, nil
}

func TestSaveContact(t *testing.T) {
	now := time.Unix(200, 0)
	verified := now.Add(-time.Second)
	reverified := now
	future := now.Add(time.Second)
	expiry := now.Add(time.Minute)
	region := value.ParseID("12345678-1234-4234-8234-123456789abc")
	id := value.ParseID("11223344-1234-4234-8234-123456789abc")
	name, url, phone := "Helper", "https://example.test/", "+10000000000"
	create := contract.ContactRecord{StaffContact: contract.StaffContact{RegionID: region}}
	update := contract.ContactRecord{StaffContact: contract.StaffContact{
		ID: id, RegionID: region, URL: &url, Phone: &phone,
		VerifiedAt: verified, ExpiresAt: expiry, Hours: contract.Hours{{DayOfWeek: 3, OpensAt: "09:00", ClosesAt: "17:00"}},
	}, IndividualName: &name}
	createData := contract.ContactChange{
		IndividualName: contract.ContactTextChange{Present: true, Value: &name},
		URL:            contract.ContactTextChange{Present: true, Value: &url}, VerifiedAt: &verified, ExpiresAt: &expiry,
	}
	clear := contract.ContactChange{Phone: contract.ContactTextChange{Present: true}, VerifiedAt: &reverified, ExpiresAt: &expiry}
	failure := errors.New("clock unavailable")

	for _, tc := range []struct {
		name     string
		current  contract.ContactRecord
		change   contract.ContactChange
		clockErr error
		wantErr  error
		calls    string
	}{
		{name: "create", current: create, change: createData, calls: "clock insert"},
		{name: "omit leaves fields", current: update, calls: "clock update"},
		{name: "explicit clear with fresh verification", current: update, change: clear, calls: "clock update"},
		{name: "reject invalid details before reading the clock", current: create, change: contract.ContactChange{}, wantErr: contract.ErrInvalidContactChange},
		{name: "clock lookup failure is operational", current: update, clockErr: failure, wantErr: failure, calls: "clock"},
		{name: "reject future verification using database time", current: update, change: contract.ContactChange{VerifiedAt: &future, ExpiresAt: &expiry}, wantErr: contract.ErrInvalidContactChange, calls: "clock"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			probe := &contactStoreProbe{databaseNow: now, clockErr: tc.clockErr}
			_, err := (ContactChanges{Store: probe}).Save(t.Context(), tc.current, tc.change)
			if !errors.Is(err, tc.wantErr) || strings.TrimSpace(probe.calls) != tc.calls {
				t.Fatalf("unexpected error or call order: %v / %s", err, probe.calls)
			}
			if err != nil {
				return
			}
			got := probe.written
			if got.ID != tc.current.ID || got.RegionID != region || got.Details.URL != &url || got.Details.IndividualName != &name {
				t.Fatal("lost scoped identity or retained contact fields")
			}
			if tc.current.ID.Valid {
				if len(got.Details.Hours) != 1 || got.Details.Hours[0].DayOfWeek != 3 {
					t.Fatal("lost omitted schedule")
				}
				if tc.change.Phone.Present != (got.Details.Phone == nil) {
					t.Fatal("explicit null and omission were treated alike")
				}
			}
		})
	}
}
