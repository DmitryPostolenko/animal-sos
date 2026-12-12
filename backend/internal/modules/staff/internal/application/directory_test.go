package application

import (
	"context"
	"strconv"
	"testing"
	"time"

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type directoryDesk struct {
	desk
	geo.Directory
	record  geo.ContactRecord
	changes int
}

func (d *directoryDesk) Geo() geo.Directory { return d }
func (d *directoryDesk) RegionPage(context.Context, bool, []value.ID, value.ID, int) ([]geo.StaffRegion, error) {
	return []geo.StaffRegion{{ID: testID(2)}, {ID: testID(5)}}, nil
}

func (d *directoryDesk) LockRegion(context.Context, value.ID) (geo.StaffRegion, error) {
	return geo.StaffRegion{ID: testID(2)}, nil
}

func (d *directoryDesk) CreateRegion(context.Context, geo.StaffCreateRegionParams) (geo.StaffRegion, error) {
	d.changes++
	return geo.StaffRegion{ID: testID(2)}, nil
}

func (d *directoryDesk) UpdateRegion(context.Context, geo.StaffUpdateRegionParams) (geo.StaffRegion, error) {
	d.changes++
	return geo.StaffRegion{ID: testID(2)}, nil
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

func (d *directoryDesk) ContactTime(context.Context) (time.Time, error) { return time.Unix(3, 0), nil }
func (d *directoryDesk) InsertContact(_ context.Context, p geo.StaffInsertContactParams) (geo.ContactRecord, error) {
	d.changes++
	d.record = geo.ContactRecord{StaffContact: geo.StaffContact{ID: testID(7), RegionID: p.RegionID, OrganizationName: p.OrganizationName, URL: p.URL, VerifiedAt: p.VerifiedAt, ExpiresAt: p.ExpiresAt}}
	return d.record, nil
}

func (d *directoryDesk) UpdateContact(context.Context, geo.StaffUpdateContactParams) (geo.ContactRecord, error) {
	d.changes++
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
	cmd := ContactCommand{RegionID: testID(2).String(), OrganizationName: OptionalContactText{Present: true, Value: &name}, URL: OptionalContactText{Present: true, Value: &link}, VerifiedAt: &contactTime{time.Unix(1, 0)}, ExpiresAt: &contactTime{time.Unix(4, 0)}}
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
