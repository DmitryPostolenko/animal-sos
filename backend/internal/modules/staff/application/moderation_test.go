package application

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	media "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	messaging "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	moderation "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/contract"
	notices "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type moderationDesk struct {
	caseDesk
	reviewPort
	changed           bool
	dropped           string
	prohibited        bool
	mediaDecisions    []media.ModerationDecision
	mediaWriteError   error
	visibilityChanges []cases.StaffVisibilityChange
	suspensionCases   []cases.SuspensionCase

	messageCalls   []messageSanctionWrite
	messageFailAt  string
	messageFailure error
	messageState   string
	messageAt      *time.Time
}

func (d *moderationDesk) Accounts() moderation.Accounts            { return d }
func (d *moderationDesk) Content() moderation.Content              { return d }
func (d *moderationDesk) Cases() cases.CaseAccess                  { return d }
func (d *moderationDesk) Visibility() cases.CaseVisibility         { return d }
func (d *moderationDesk) Suspension() cases.SuspensionCoordination { return d }
func (d *moderationDesk) Coordinate(_ context.Context, _ value.ID, ids []value.ID) error {
	d.handoffs += len(ids)
	return nil
}
func (d *moderationDesk) Apply(_ context.Context, change cases.StaffVisibilityChange) error {
	d.visibilityChanges = append(d.visibilityChanges, change)
	return nil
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
func (d *moderationDesk) AccountStatus() identity.AccountStatusWriter { return d }
func (d *moderationDesk) ChangeAccountStatus(context.Context, identity.AccountStatusChange) error {
	d.changed = true
	return nil
}
func (d *moderationDesk) CheckStaffGrants(context.Context, value.ID) (moderation.StaffCheckStaffGrantsResult, error) {
	return moderation.StaffCheckStaffGrantsResult{}, nil
}
func (d *moderationDesk) LockCases(context.Context, value.ID) ([]cases.SuspensionCase, error) {
	if d.suspensionCases != nil {
		return d.suspensionCases, nil
	}
	return []cases.SuspensionCase{{ID: testID(8), RegionID: testID(9)}}, nil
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
func (d *moderationDesk) MediaModeration() media.ModerationWriter { return d }
func (d *moderationDesk) ApplyDecision(_ context.Context, p media.ModerationDecision) (media.ModerationResult, error) {
	d.mediaDecisions = append(d.mediaDecisions, p)
	return media.ModerationResult{Processing: "failed", Moderation: p.Moderation, Sensitivity: p.Sensitivity}, d.mediaWriteError
}
func (d *moderationDesk) LockMessage(context.Context, value.ID, value.ID) (moderation.StaffLockMessageResult, error) {
	state := d.messageState
	if state == "" {
		state = "visible"
	}
	return moderation.StaffLockMessageResult{ID: testID(4), State: state, EventID: testID(6), UpdatedAt: d.messageAt}, nil
}

type messageSanctionWrite struct {
	owner string
	id    value.ID
	state string
}

func (d *moderationDesk) MessageModeration() messaging.ModerationWriter { return d }
func (d *moderationDesk) MessageJobs() cases.MessageJobs                { return d }
func (d *moderationDesk) MessageInbox() notices.MessageInbox            { return d }

func (d *moderationDesk) recordMessageWrite(owner string, id value.ID, state string) error {
	d.messageCalls = append(d.messageCalls, messageSanctionWrite{owner, id, state})
	if d.messageFailAt == owner {
		return d.messageFailure
	}
	return nil
}

func (d *moderationDesk) ApplyMessageDecision(_ context.Context, id value.ID, state string) (messaging.ModerationResult, error) {
	if err := d.recordMessageWrite("messaging", id, state); err != nil {
		return messaging.ModerationResult{}, err
	}
	now := time.Unix(200, 0)
	d.messageState, d.messageAt = state, &now
	return messaging.ModerationResult{State: state, UpdatedAt: &now}, nil
}
func (d *moderationDesk) SupersedeCaseMessage(_ context.Context, event value.ID) error {
	d.dropped += "jobs "
	return d.recordMessageWrite("jobs", event, "")
}
func (d *moderationDesk) RemoveCaseMessageNotice(_ context.Context, event value.ID) error {
	d.dropped += "inbox"
	return d.recordMessageWrite("inbox", event, "")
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
	d.suspensionCases = []cases.SuspensionCase{
		{ID: testID(8), RegionID: testID(2)},
		{ID: testID(9), RegionID: testID(9)},
	}
	d.regional = true
	if err := suspend(); err != errAccessDenied || d.changed || d.handoffs != 0 {
		t.Fatal("a later out-of-scope case must prevent all coordination", err)
	}
	d.suspensionCases[1].RegionID = testID(2)
	d.suspensionCases[1].Version = MaxStaffCaseVersion
	previousReceipt := d.receipt
	if err := suspend(); err != staffTransitionDenied || d.changed || d.handoffs != 0 || d.receipt != previousReceipt {
		t.Fatal("a later version-limit case must prevent all coordination, status and receipt writes", err)
	}
	d.suspensionCases[1].Version = 0
	d.regional = false
	if err := suspend(); err != nil || !d.changed || d.handoffs != 2 {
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
	input := ModerateCaseInput{Action: "hide"}
	key := request("visibility")
	beforeReads := d.reads
	if _, err := s.ApplyVisibility(ctx, c, id, key, 2, input, "reason"); err != staffCaseVersionConflict || len(d.visibilityChanges) != 0 {
		t.Fatal("stale version reached Cases", err)
	}
	for range 2 {
		if _, err := s.ApplyVisibility(ctx, c, id, key, 1, input, "reason"); err != nil {
			t.Fatal(err)
		}
	}
	want := cases.StaffVisibilityChange{
		Case:  cases.StaffLockedCase{ID: id, RegionID: testID(2), Status: "open", Version: 1},
		Actor: testID(1), Action: "hide",
	}
	if len(d.visibilityChanges) != 1 || d.visibilityChanges[0] != want || d.reads != beforeReads+2 {
		t.Fatalf("visibility dispatch or replay diverged: %+v, %d private reads", d.visibilityChanges, d.reads)
	}
}

func TestMediaDecisionUsesOwnerWriter(t *testing.T) {
	d := &moderationDesk{}
	s := Moderation{Access: testAccess(), Work: inMemory[ModerationStore](d)}
	ctx, c, id := t.Context(), signedIn(), testID(4)
	key := request("moderate_media")
	decide := func() (moderation.StaffMediaState, error) {
		return s.ReviewMedia(ctx, c, id, key, DecideMediaInput{Moderation: "blocked", Sensitivity: "prohibited"}, "reason")
	}
	writeFailure := errors.New("media writer failed")
	d.mediaWriteError = writeFailure
	if _, err := decide(); err != writeFailure || d.receipt != nil || len(d.audit) != 0 {
		t.Fatalf("writer error must reach the transaction without a receipt or audit: %v", err)
	}
	d.mediaWriteError = nil
	got, err := decide()
	want := moderation.StaffMediaState{ID: id, Processing: "failed", Moderation: "blocked", Sensitivity: "prohibited"}
	if err != nil || got != want {
		t.Fatalf("expected the owner adapter's stored state: got %+v, err %v", got, err)
	}
	if _, err := decide(); err != nil {
		t.Fatal(err)
	}
	wantDecision := media.ModerationDecision{MediaID: id, Moderation: "blocked", Sensitivity: "prohibited"}
	if len(d.mediaDecisions) != 2 || d.mediaDecisions[0] != wantDecision || d.mediaDecisions[1] != wantDecision ||
		d.receipt == nil || d.receipt.ResultID != id || d.actions() != "moderate" {
		t.Fatal("only fresh requests should reach the owner and only success should record a receipt and audit")
	}
}

func TestMessageSanctionUsesOwnerWrites(t *testing.T) {
	ctx, c, id, event := t.Context(), signedIn(), testID(4), testID(6)
	hide := ModerateMessageInput{Action: "hide"}
	wantWrites := []messageSanctionWrite{
		{"messaging", id, "hidden"}, {"jobs", event, ""}, {"inbox", event, ""},
	}
	for i, failed := range wantWrites {
		t.Run(failed.owner+" failure stops the workflow before audit", func(t *testing.T) {
			problem := errors.New("owner write failed")
			d := &moderationDesk{messageFailAt: failed.owner, messageFailure: problem}
			s := Moderation{Access: testAccess(), Work: inMemory[ModerationStore](d)}
			_, err := s.ReviewMessage(ctx, c, id, request("moderate_message"), hide, "reason")
			if err != problem || d.receipt != nil || len(d.audit) != 0 || !slices.Equal(d.messageCalls, wantWrites[:i+1]) {
				t.Fatalf("owner failure should stop subsequent writes and receipt/audit: got err %v, sequence %+v", err, d.messageCalls)
			}
		})
	}
	t.Run("success replays without writes and restores without delivery cleanup", func(t *testing.T) {
		d := &moderationDesk{}
		s := Moderation{Access: testAccess(), Work: inMemory[ModerationStore](d)}
		key := request("moderate_message")
		for range 2 {
			got, err := s.ReviewMessage(ctx, c, id, key, hide, "reason")
			if err != nil || got.ID != id || got.State != "hidden" || got.UpdatedAt == nil || got.UpdatedAt.Unix() != 200 {
				t.Fatalf("wanted the owner's stored state on both fresh request and replay: got %+v, err %v", got, err)
			}
		}
		if !slices.Equal(d.messageCalls, wantWrites) || d.receipt == nil || d.receipt.ResultID != id || d.actions() != "moderate" {
			t.Fatal("hidden decision did not call each owner once in order before recording")
		}
		d.messageCalls = nil
		key.KeyDigest = []byte("restore")
		got, err := s.ReviewMessage(ctx, c, id, key, ModerateMessageInput{Action: "restore"}, "reason")
		if err != nil || got.State != "visible" || !slices.Equal(d.messageCalls, []messageSanctionWrite{{"messaging", id, "visible"}}) ||
			d.actions() != "moderate,moderate" {
			t.Fatal("restoring should update the message without touching delivery")
		}
	})
}
