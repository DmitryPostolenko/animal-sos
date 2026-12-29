package application

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type directoryDesk struct {
	desk
	geo.Directory
	record    geo.ContactRecord
	changes   int
	enabled   bool
	restored  []value.ID
	resumed   []value.ID
	resumeErr error
}

func (d *directoryDesk) Geo() geo.Directory { return d }
func (d *directoryDesk) RegionPage(context.Context, bool, []value.ID, value.ID, int) ([]geo.StaffRegion, error) {
	return []geo.StaffRegion{{ID: testID(2)}, {ID: testID(5)}}, nil
}

func (d *directoryDesk) LockRegion(context.Context, value.ID) (geo.StaffRegion, error) {
	return geo.StaffRegion{ID: testID(2), Enabled: d.enabled}, nil
}

func (d *directoryDesk) SaveRegion(_ context.Context, p geo.RegionChange) (geo.StaffRegion, error) {
	d.changes++
	if p.Enabled != nil {
		d.enabled = *p.Enabled
	}
	return geo.StaffRegion{ID: testID(2), Enabled: d.enabled}, nil
}

func (d *directoryDesk) RegionCoordination() cases.RegionCoordination { return d }

func (d *directoryDesk) ResumeMissedDispatches(_ context.Context, id value.ID) error {
	d.resumed = append(d.resumed, id)
	return d.resumeErr
}

func (d *directoryDesk) RetireRestoredRegionHolds(_ context.Context, id value.ID) error {
	d.restored = append(d.restored, id)
	return nil
}

func TestRegionCoverageRechecksAccessWithoutDispatch(t *testing.T) {
	d := &directoryDesk{enabled: true}
	s := Directory{Access: testAccess(), Work: inMemory[DirectoryStore](d)}
	radius := 2000
	for key, cmd := range map[string]RegionCommand{
		"radius": {ID: testID(2), ResponderRadiusMaxM: &radius},
		"area":   {ID: testID(2), Polygon: new(geo.Polygon)},
	} {
		if _, err := s.SaveRegion(t.Context(), signedIn(), false, cmd, request(key), "coverage"); err != nil {
			t.Fatal(err)
		}
	}
	if len(d.resumed) != 0 || len(d.restored) != 2 || d.restored[0] != testID(2) || d.restored[1] != testID(2) {
		t.Fatal("changing live coverage should only recheck assignment access")
	}
}

func TestRegionDispatchResumption(t *testing.T) {
	d := &directoryDesk{}
	s := Directory{Access: testAccess(), Work: inMemory[DirectoryStore](d)}
	save := func(key string, create, enabled bool) error {
		cmd := RegionCommand{Enabled: &enabled}
		if !create {
			cmd.ID = testID(2)
		}
		_, err := s.SaveRegion(t.Context(), signedIn(), create, cmd, request(key), "change")
		return err
	}
	for _, step := range []struct {
		key             string
		create, enabled bool
	}{
		{"create", true, true}, {"same", false, true}, {"disable", false, false},
		{"resume", false, true}, {"resume", false, true},
	} {
		if err := save(step.key, step.create, step.enabled); err != nil {
			t.Fatal(err)
		}
	}
	if d.changes != 4 || len(d.audit) != 4 || len(d.resumed) != 1 || d.resumed[0] != testID(2) || len(d.restored) != 1 {
		t.Fatal("only the first disabled-to-enabled change should resume dispatches")
	}
	d.enabled, d.resumeErr = false, errors.New("dispatch failed")
	if err := save("failure", false, true); !errors.Is(err, d.resumeErr) || d.receipt.Operation != "resume" || len(d.audit) != 4 {
		t.Fatal("failed dispatch resumption must abort before receipt and audit")
	}
}

func (d *directoryDesk) ContactPage(context.Context, geo.StaffContactPageParams) ([]geo.StaffContact, error) {
	return []geo.StaffContact{d.record.StaffContact}, nil
}

func (d *directoryDesk) CheckContactRegion(context.Context, value.ID) (value.ID, error) {
	return testID(2), nil
}

func (d *directoryDesk) LockContact(context.Context, value.ID, bool, []value.ID) (geo.ContactRecord, error) {
	return d.record, nil
}

func (d *directoryDesk) SaveContact(_ context.Context, current geo.ContactRecord, change geo.ContactChange) (geo.ContactRecord, error) {
	d.changes++
	if !current.ID.Valid {
		d.record = geo.ContactRecord{StaffContact: geo.StaffContact{
			ID: testID(7), RegionID: current.RegionID,
			OrganizationName: change.OrganizationName.Value, URL: change.URL.Value,
			VerifiedAt: *change.VerifiedAt, ExpiresAt: *change.ExpiresAt,
		}}
	}
	return d.record, nil
}

func (d *directoryDesk) RemoveContact(context.Context, value.ID) error {
	d.record.Removed = true
	d.changes++
	return nil
}

func TestStaffDirectory(t *testing.T) {
	d := &directoryDesk{}
	s := Directory{Access: testAccess(), Work: inMemory[DirectoryStore](d)}
	ctx, c := t.Context(), signedIn()
	list, err := s.ListRegions(ctx, c, "limit=1")
	if err != nil || list.NextCursor == nil {
		t.Fatal(err)
	}
	if _, err = s.ListContacts(ctx, c, "cursor="+*list.NextCursor); err != ErrInvalidInput {
		t.Fatal("cursor accepted for other directory", err)
	}
	for _, create := range []bool{true, false} {
		cmd := RegionCommand{}
		if !create {
			cmd.ID = testID(2)
		}
		if _, err = s.SaveRegion(ctx, c, create, cmd, request(strconv.FormatBool(create)), "change"); err != nil {
			t.Fatal(err)
		}
	}
	name, link := "Demo", "https://example.test"
	cmd := ContactCommand{RegionID: testID(2).String(), OrganizationName: OptionalContactText{Present: true, Value: &name}, URL: OptionalContactText{Present: true, Value: &link}, VerifiedAt: new(time.Unix(1, 0)), ExpiresAt: new(time.Unix(4, 0))}
	for _, op := range []string{"create_contact", "update_contact", "remove_contact", "remove_contact"} {
		if _, err = s.SaveContact(ctx, c, op, cmd, request(op)); err != nil {
			t.Fatal(op, err)
		}
		cmd = ContactCommand{ID: testID(7)}
	}
	if list, err := s.ListContacts(ctx, c, ""); err != nil || len(list.Items) != 1 || d.changes != 5 {
		t.Fatal(err, d.changes)
	}
	d.regional = true
	if _, err = s.SaveRegion(ctx, c, true, RegionCommand{}, request("deny"), ""); err != errAccessDenied {
		t.Fatal(err)
	}
}
