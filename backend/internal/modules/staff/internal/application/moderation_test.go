package application

import (
	"context"
	"testing"
	"time"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	moderation "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type moderationDesk struct {
	caseDesk
	reviewPort
	changed    bool
	dropped    string
	prohibited bool
}

func (d *moderationDesk) Accounts() moderation.Accounts            { return d }
func (d *moderationDesk) Content() moderation.Content              { return d }
func (d *moderationDesk) Cases() cases.CaseAccess                  { return d }
func (d *moderationDesk) Coverage() geo.Coverage                   { return nil }
func (d *moderationDesk) Clock(context.Context) (time.Time, error) { return time.Unix(100, 0), nil }
func (d *moderationDesk) Assignment(context.Context, value.ID) (value.ID, error) {
	return value.ID{}, value.ErrMissing
}
func (d *moderationDesk) Handoff(context.Context, value.ID) error { d.handoffs++; return nil }
func (d *moderationDesk) ReadCaseModeration(context.Context, value.ID) (cases.StaffReadCaseModerationResult, error) {
	return cases.StaffReadCaseModerationResult{Visibility: "listed", State: "normal"}, nil
}
func (d *moderationDesk) ModerateCase(context.Context, cases.StaffModerateCaseParams) error {
	return nil
}
func (d *moderationDesk) ChangeVisibility(context.Context, value.ID, *float64, *float64) error {
	return nil
}
func (d *moderationDesk) RecordModeration(context.Context, value.ID, value.ID, time.Time) (value.ID, error) {
	return testID(6), nil
}
func (d *moderationDesk) LockModerationAccount(context.Context, value.ID) (moderation.StaffLockModerationAccountResult, error) {
	return moderation.StaffLockModerationAccountResult{ID: testID(4), Status: "active"}, nil
}
func (d *moderationDesk) AccountRegion(context.Context, value.ID, bool, bool, []value.ID) (value.ID, error) {
	return testID(2), nil
}
func (d *moderationDesk) ContactEmail(context.Context, value.ID) (string, error) {
	return "staff@example.test", nil
}
func (d *moderationDesk) BlockPage(context.Context, moderation.StaffBlockPageParams) ([]moderation.StaffBlock, error) {
	return []moderation.StaffBlock{{ID: testID(7)}}, nil
}
func (d *moderationDesk) ChangeUserStatus(context.Context, value.ID, string, value.ID) error {
	d.changed = true
	return nil
}
func (d *moderationDesk) CheckStaffGrants(context.Context, value.ID) (moderation.StaffCheckStaffGrantsResult, error) {
	return moderation.StaffCheckStaffGrantsResult{}, nil
}
func (d *moderationDesk) CoordinatedCases(context.Context, value.ID) ([]moderation.ModerationHandoff, error) {
	return []moderation.ModerationHandoff{{ID: testID(8), RegionID: testID(9)}}, nil
}
func (d *moderationDesk) InsertNotice(context.Context, value.ID, string) (moderation.StaffInsertNoticeResult, error) {
	return moderation.StaffInsertNoticeResult{Notice: testID(5)}, nil
}
func (d *moderationDesk) MediaReviewPage(context.Context, moderation.StaffMediaReviewPageParams) ([]moderation.StaffMediaReviewItem, error) {
	return []moderation.StaffMediaReviewItem{{}}, nil
}
func (d *moderationDesk) ContentCase(context.Context, value.ID, string) (value.ID, error) {
	return testID(8), nil
}
func (d *moderationDesk) LockReviewMedia(context.Context, value.ID, value.ID) (moderation.StaffLockReviewMediaResult, error) {
	out := moderation.StaffLockReviewMediaResult{ID: testID(4), Processing: "ready"}
	if d.prohibited {
		out.Sensitivity = "prohibited"
	}
	return out, nil
}
func (d *moderationDesk) ApplyMediaDecision(context.Context, value.ID, string, string) (moderation.StaffApplyMediaDecisionResult, error) {
	return moderation.StaffApplyMediaDecisionResult{Moderation: "blocked"}, nil
}
func (d *moderationDesk) LockMessage(context.Context, value.ID, value.ID) (moderation.StaffLockMessageResult, error) {
	return moderation.StaffLockMessageResult{ID: testID(4), State: "visible", EventID: testID(6)}, nil
}
func (d *moderationDesk) ModerateMessage(context.Context, value.ID, string) (moderation.StaffModerateMessageResult, error) {
	return moderation.StaffModerateMessageResult{State: "hidden"}, nil
}
func (d *moderationDesk) CancelMessageJobs(context.Context, value.ID) error {
	d.dropped += "jobs "
	return nil
}
func (d *moderationDesk) RemoveMessageNotifications(context.Context, value.ID) error {
	d.dropped += "inbox"
	return nil
}

func TestAccountModeration(t *testing.T) {
	d := &moderationDesk{}
	s := Moderation{Access: testAccess(), Work: inMemory[ModerationStore](d)}
	ctx, c, id := t.Context(), signedIn(), testID(4)
	if a, err := s.ModerationAccountDetail(ctx, c, id); err != nil || a.Status != "active" {
		t.Fatal(err)
	}
	if out, err := s.ModerationContact(ctx, c, id, "reason"); err != nil || out == "" {
		t.Fatal(err)
	}
	if items, err := s.ModerationBlocks(ctx, c, id, "", 5); err != nil || len(items.Items) != 1 {
		t.Fatal(err)
	}
	if notice, _, err := s.IssueWarning(ctx, c, id, request("warning"), WarnModerationUserInput{}, "reason"); err != nil || !notice.Valid {
		t.Fatal(err)
	}
	suspend := func() error {
		_, err := s.UpdateAccountStatus(ctx, c, id, ChangeModerationUserStatusInput{Status: "suspended"}, request("suspend"), "reason")
		return err
	}
	d.regional = true
	if err := suspend(); err != errAccessDenied || d.changed || d.handoffs != 0 {
		t.Fatal("foreign region changed", err)
	}
	d.regional = false
	if err := suspend(); err != nil || !d.changed || d.handoffs != 1 {
		t.Fatal(err, d.handoffs)
	}
}

func TestContentModeration(t *testing.T) {
	d := &moderationDesk{}
	s := Moderation{Access: testAccess(), Work: inMemory[ModerationStore](d)}
	ctx, c, id := t.Context(), signedIn(), testID(4)
	if page, err := s.ListMedia(ctx, c, ""); err != nil || len(page.Items) != 1 {
		t.Fatal(err)
	}
	d.prohibited = true
	if _, err := s.ReviewMedia(ctx, c, id, request("allow"), DecideMediaInput{Moderation: "allowed_restricted"}, "reason"); err != staffTransitionDenied {
		t.Fatal(err)
	}
	if out, err := s.ReviewMedia(ctx, c, id, request("block"), DecideMediaInput{Moderation: "blocked", Sensitivity: "prohibited"}, "reason"); err != nil || out.Moderation != "blocked" {
		t.Fatal(err)
	}
	if _, err := s.ReviewMessage(ctx, c, id, request("hide"), ModerateMessageInput{Action: "hide"}, "reason"); err != nil || d.dropped != "jobs inbox" {
		t.Fatal(err, d.dropped)
	}
	if _, err := s.ApplyVisibility(ctx, c, id, request("visibility"), 1, ModerateCaseInput{Action: "hide"}, "reason"); err != nil || d.handoffs != 1 {
		t.Fatal(err, d.handoffs)
	}
}
