package application

import (
	"context"
	"errors"
	"slices"
	"testing"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	moderation "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type accountStatusDesk struct {
	moderationDesk
	trace       []string
	writes      []identity.AccountStatusChange
	protected   bool
	statusError error
}

func (d *accountStatusDesk) Accounts() moderation.Accounts                   { return d }
func (d *accountStatusDesk) Cases() cases.CaseAccess                         { return d }
func (d *accountStatusDesk) AccountStatus() identity.AccountModerationTarget { return d }
func (d *accountStatusDesk) LockRoleChanges(context.Context) error {
	d.trace = append(d.trace, "global role lock")
	return nil
}
func (d *accountStatusDesk) LockModerationAccount(ctx context.Context, id value.ID) (identity.LockedModerationAccount, error) {
	d.trace = append(d.trace, "identity account lock")
	return d.moderationDesk.LockModerationAccount(ctx, id)
}
func (d *accountStatusDesk) AccountRegion(ctx context.Context, id value.ID, operational, global bool, regions []value.ID) (value.ID, error) {
	d.trace = append(d.trace, "current scope")
	return d.moderationDesk.AccountRegion(ctx, id, operational, global, regions)
}
func (d *accountStatusDesk) CheckStaffGrants(context.Context, value.ID) (moderation.StaffCheckStaffGrantsResult, error) {
	d.trace = append(d.trace, "protected target guard")
	return moderation.StaffCheckStaffGrantsResult{Staff: d.protected, AdminTarget: d.protected}, nil
}
func (d *accountStatusDesk) ReadRequest(ctx context.Context, actor value.ID, op string, digest []byte) (ReadRequestResult, error) {
	d.trace = append(d.trace, "receipt lookup")
	return d.moderationDesk.ReadRequest(ctx, actor, op, digest)
}
func (d *accountStatusDesk) Suspension() cases.SuspensionCoordination { return d }
func (d *accountStatusDesk) LockCases(ctx context.Context, target value.ID) ([]cases.SuspensionCase, error) {
	d.trace = append(d.trace, "rescue case locks")
	return d.moderationDesk.LockCases(ctx, target)
}
func (d *accountStatusDesk) Coordinate(ctx context.Context, actor value.ID, ids []value.ID) error {
	d.trace = append(d.trace, "rescue coordination")
	return d.moderationDesk.Coordinate(ctx, actor, ids)
}
func (d *accountStatusDesk) ChangeAccountStatus(_ context.Context, p identity.AccountStatusChange) error {
	d.trace = append(d.trace, "identity status")
	d.writes = append(d.writes, p)
	return d.statusError
}

func TestAccountStatusUsesIdentityWriter(t *testing.T) {
	ctx, c, id := t.Context(), signedIn(), testID(4)
	body, key := ChangeModerationUserStatusInput{Status: "suspended"}, request("moderate_account")
	t.Run("coordination precedes the Identity write and an owner failure is not recorded", func(t *testing.T) {
		failure := errors.New("account status writer failed")
		d := &accountStatusDesk{statusError: failure}
		s := Moderation{Access: testAccess(), Work: inMemory[ModerationStore](d)}
		want := identity.AccountStatusChange{AccountID: id, Status: "suspended", RegionID: testID(2)}
		wantOrder := []string{"global role lock", "identity account lock", "current scope", "protected target guard", "receipt lookup", "rescue case locks", "rescue coordination", "identity status"}
		if _, err := s.UpdateAccountStatus(ctx, c, id, body, key, "reason"); err != failure ||
			!slices.Equal(d.writes, []identity.AccountStatusChange{want}) || !slices.Equal(d.trace, wantOrder) ||
			d.receipt != nil || len(d.audit) != 0 {
			t.Fatalf("wrong account status write order or failure: got err %v, trace %v", err, d.trace)
		}
		d.trace, d.writes, d.statusError = nil, nil, nil
		got, err := s.UpdateAccountStatus(ctx, c, id, body, key, "reason")
		if err != nil || got.Status != "suspended" || !slices.Equal(d.trace, wantOrder) ||
			!slices.Equal(d.writes, []identity.AccountStatusChange{want}) || d.receipt == nil ||
			d.receipt.ResultID != id || d.actions() != "change_status" {
			t.Fatalf("successful account status write did not retain the Staff outcome: got %v, trace %v", err, d.trace)
		}
	})
	t.Run("matching old receipt cannot bypass the last active administrator guard", func(t *testing.T) {
		d := &accountStatusDesk{protected: true}
		d.receipt = &RecordRequestParams{Operation: key.Operation, KeyDigest: key.KeyDigest, CommandDigest: key.CommandDigest, ResultID: id}
		s := Moderation{Access: testAccess(), Work: inMemory[ModerationStore](d)}
		_, err := s.UpdateAccountStatus(ctx, c, id, body, key, "reason")
		want := []string{"global role lock", "identity account lock", "current scope", "protected target guard"}
		if err != errLastActiveAdmin || !slices.Equal(d.trace, want) || d.handoffs != 0 || len(d.writes) != 0 || len(d.audit) != 0 {
			t.Fatalf("matching receipt bypassed the current guard: got err %v, trace %v", err, d.trace)
		}
	})
	t.Run("an unchanged status does not call Rescue or change Identity status", func(t *testing.T) {
		d := &accountStatusDesk{}
		s := Moderation{Access: testAccess(), Work: inMemory[ModerationStore](d)}
		got, err := s.UpdateAccountStatus(ctx, c, id, ChangeModerationUserStatusInput{Status: "active"}, key, "reason")
		want := []string{"global role lock", "identity account lock", "current scope", "protected target guard", "receipt lookup"}
		if err != nil || got.Status != "active" || !slices.Equal(d.trace, want) || d.handoffs != 0 ||
			len(d.writes) != 0 || d.receipt == nil || d.actions() != "change_status" {
			t.Fatalf("unchanged status reached owner writes or lost the existing receipt/audit: got err %v, trace %v", err, d.trace)
		}
	})
}
