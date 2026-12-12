package command

import (
	"context"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type edits struct {
	accountStore
	receipt  *Receipt
	change   PointChange
	event    EditEvent
	eligible bool
	saves    int
}

func (s *edits) ReporterCase(context.Context, value.ID, value.ID) (Editable, error) {
	return Editable{Status: "accepted", Version: 2, Visibility: "listed"}, nil
}

func (s *edits) UpdateReceipt(context.Context, ReceiptKey) (*Receipt, error) { return s.receipt, nil }
func (s *edits) SaveUpdate(_ context.Context, _ ReceiptKey, r Receipt, _ time.Time) error {
	s.receipt = &r
	s.saves++
	return nil
}

func (s *edits) PatchAssignment(context.Context, value.ID) (ContactGrant, error) {
	return ContactGrant{ID: grantID, ResponderID: actorID}, nil
}

func (s *edits) PatchPoint(context.Context, value.ID) (geo.Point, error) { return geo.Point{}, nil }
func (s *edits) UpdateLocation(_ context.Context, _ value.ID, change PointChange, _ time.Time) error {
	s.change = change
	return nil
}

func (s *edits) UpdateCase(context.Context, value.ID, Editable, bool, time.Time) error { return nil }
func (s *edits) StillEligible(context.Context, value.ID, value.ID) (bool, error) {
	return s.eligible, nil
}

func (s *edits) SetSharing(context.Context, value.ID, bool) error     { return nil }
func (s *edits) UpdateDetails(context.Context, value.ID, Patch) error { return nil }
func (s *edits) RecordEdit(_ context.Context, e EditEvent) error      { s.event = e; return nil }

func TestEdit(t *testing.T) {
	s := new(edits)
	use := Edit{Work: work[EditStore](s), Digest: digest, ReportsEnabled: true}
	patch := Patch{Location: &Location{Point: geo.Point{Lat: 1}}}
	run := func(version int64, want error) {
		t.Helper()
		_, err := use.Execute(t.Context(), credentials, Expected{Version: version}, caseID, patch, "test")
		if err != want {
			t.Fatalf("got %v want %v", err, want)
		}
	}
	run(1, contract.ErrVersionConflict)
	run(2, contract.ErrReassignmentRequired)
	if s.saves != 0 || s.event.ID.Valid {
		t.Fatal("rejected edit recorded")
	}
	s.eligible = true
	patch.ContactSharing = &ContactPatch{ShareWithAssignee: true, AssignmentID: actorID}
	run(2, contract.ErrAssignmentChanged)
	patch.ContactSharing.AssignmentID = grantID
	run(2, nil)
	if !s.change.ClearPublicArea || !s.change.Reproject || s.event.Type != "location_updated" || s.event.Notice != "case_location_changed" || s.event.Dispatch {
		t.Fatal("wrong notification after move")
	}
	run(2, nil)
	run(3, contract.ErrKeyReused)
	if s.saves != 1 || s.views != 2 {
		t.Fatal("edit replay")
	}
}
