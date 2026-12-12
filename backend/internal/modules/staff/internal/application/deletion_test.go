package application

import (
	"context"
	"testing"

	erasure "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type eraseDesk struct {
	desk
	count int
}

func (d *eraseDesk) Erase() erasure.Erasure     { return d }
func (d *eraseDesk) Requests() erasure.Requests { return d }
func (d *eraseDesk) LockDeletionAccount(context.Context, value.ID) (value.ID, error) {
	return testID(5), nil
}

func (d *eraseDesk) LockDeletionCase(context.Context, value.ID) (erasure.StaffLockDeletionCaseResult, error) {
	return erasure.StaffLockDeletionCaseResult{Region: testID(2), Current: 3}, nil
}

func (d *eraseDesk) StartCase(context.Context, value.ID, value.ID) error { d.count++; return nil }
func (d *eraseDesk) StartAccount(context.Context, value.ID) (erasure.Receipt, error) {
	d.count++
	return erasure.Receipt{ID: testID(8)}, nil
}

func (d *eraseDesk) DeletionPage(context.Context, erasure.StaffDeletionPageParams) ([]erasure.Status, error) {
	return []erasure.Status{{ID: testID(8)}}, nil
}

func TestStaffErasure(t *testing.T) {
	d := &eraseDesk{}
	s := Deletion{Access: testAccess(), Work: inMemory[DeletionStore](d)}
	run := func(target string, version int64) error {
		_, err := s.SubmitDeletion(t.Context(), signedIn(), target, request(target), testID(5), DeletionCommand{Version: version, Confirm: true, Reason: "reason"})
		return err
	}
	for _, command := range []DeletionCommand{{Reason: "reason"}, {Confirm: true, Reason: " "}} {
		_, err := s.SubmitDeletion(t.Context(), signedIn(), "user", request("user"), testID(5), command)
		if err != ErrInvalidInput || d.count != 0 || d.actions() != "" {
			t.Fatal("erasure without confirmation and reason", err)
		}
	}
	if err := run("unknown", 1); err != ErrInvalidInput || d.count != 0 {
		t.Fatal("unknown deletion target accepted", err)
	}
	if err := run("case", 2); err != staffCaseVersionConflict {
		t.Fatal(err)
	}
	for range 2 {
		if err := run("case", 3); err != nil {
			t.Fatal(err)
		}
	}
	if d.count != 1 || d.actions() != "request_deletion" {
		t.Fatal(d.count, d.actions())
	}
	d.stale = true
	if err := run("user", 0); err != errStepUpRequired || d.count != 1 {
		t.Fatal(err)
	}
	d.stale = false
	if err := run("user", 0); err != nil || d.count != 2 {
		t.Fatal(err)
	}
	if list, err := s.ListDeletions(t.Context(), signedIn(), ""); err != nil || len(list.Items) != 1 {
		t.Fatal(err)
	}
}
