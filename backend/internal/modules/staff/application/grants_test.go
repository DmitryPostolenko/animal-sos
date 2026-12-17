package application

import (
	"context"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type roleDesk struct {
	desk
	last    bool
	revoked bool
	cleared bool
}

func (d *roleDesk) LockRoleAccount(context.Context, value.ID) (string, error) { return "active", nil }
func (d *roleDesk) CheckRoleRegion(context.Context, value.ID) (value.ID, error) {
	return testID(2), nil
}

func (d *roleDesk) ExpireRoleRequest(context.Context, value.ID, string, []byte) error { return nil }
func (d *roleDesk) RoleRequest(context.Context, value.ID, string, []byte) (RoleRequestResult, error) {
	return RoleRequestResult{}, value.ErrMissing
}

func (d *roleDesk) SaveRoleRequest(context.Context, SaveRoleRequestParams) error { return nil }
func (d *roleDesk) CreateRole(context.Context, value.ID, string, value.ID) (RoleGrant, error) {
	return RoleGrant{ID: testID(7)}, nil
}

func (d *roleDesk) ReadRole(context.Context, value.ID, value.ID) (RoleGrant, error) {
	return RoleGrant{ID: testID(7), Role: "admin"}, nil
}

func (d *roleDesk) LockOtherAdmins(context.Context, value.ID) (value.ID, error) {
	if d.last {
		return value.ID{}, value.ErrMissing
	}
	return testID(8), nil
}

func (d *roleDesk) RevokeRole(context.Context, value.ID) error     { return nil }
func (d *roleDesk) RevokeSessions(context.Context, value.ID) error { d.revoked = true; return nil }
func (d *roleDesk) ClearPendingSessions(context.Context, value.ID) error {
	d.cleared = true
	return nil
}

func (d *roleDesk) AuditPage(context.Context, AuditPageParams) ([]AuditEvent, error) {
	return []AuditEvent{{ID: testID(4)}}, nil
}

func TestRoleChangesAndAudit(t *testing.T) {
	d := &roleDesk{}
	s := Grants{Access: testAccess(), Work: inMemory[GrantsStore](d)}
	action := func(op string) error {
		_, err := s.ApplyRoleChange(t.Context(), signedIn(), op, StaffRoleCommand{UserID: testID(4), GrantID: testID(7), Role: "admin", Reason: "private"}, nil, nil)
		return err
	}
	if err := action("grant_role"); err != nil || d.actions() != "grant_role" || d.audit[0].Reason == "private" {
		t.Fatal(err, d.actions())
	}
	d.last = true
	if err := action("revoke_role"); err != errLastActiveAdmin || d.revoked {
		t.Fatal(err)
	}
	d.last = false
	if err := action("revoke_role"); err != nil || !d.revoked || !d.cleared {
		t.Fatal(err)
	}
	if out, err := s.AuditLog(t.Context(), signedIn(), auditFilters{}, "", 10); err != nil || len(out.Items) != 1 {
		t.Fatal(err)
	}
	d.regional = true
	if _, err := s.AuditLog(t.Context(), signedIn(), auditFilters{RegionID: testID(9)}, "", 10); err != errAccessDenied {
		t.Fatal(err)
	}
	d.failAudit = context.Canceled
	if err := action("grant_role"); err != context.Canceled {
		t.Fatal("audit failure hidden", err)
	}
}
