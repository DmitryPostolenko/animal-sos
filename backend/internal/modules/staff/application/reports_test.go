package application

import (
	"context"
	"slices"
	"testing"

	messaging "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	moderation "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type reviewPort struct{ moderation.Review }
type reportDesk struct {
	desk
	reviewPort
	replies, replyReplays  int
	decisions, replays     int
	appeals, appealReplays int
	scopeTrace             []string
	caseRegionError        error
	reportStatus           string
	appealStatus           string
	messageID              value.ID
	readMessage            messaging.StaffReportMessage
}

func (d *reportDesk) ReportMessage() messaging.StaffReportMessage { return d.readMessage }

func (d *reportDesk) Reports() moderation.Reports     { return d }
func (d *reportDesk) LimitWait(context.Context) error { return nil }
func (d *reportDesk) ReportPage(context.Context, moderation.StaffReportPageParams) ([]moderation.ReportSummary, error) {
	return []moderation.ReportSummary{{}}, nil
}

func (d *reportDesk) ReportCase(_ context.Context, id value.ID, _ bool, _ []value.ID) (moderation.StaffReportCaseResult, error) {
	d.scopeTrace = append(d.scopeTrace, "report lock")
	report := moderation.StaffReportCaseResult{ID: id, Owner: testID(5), Status: "pending_review", CaseID: testID(6)}
	if d.reportStatus != "" {
		report.Status, report.Decision = d.reportStatus, testID(7)
	}
	return report, nil
}

func (d *reportDesk) LockReportCaseRegion(context.Context, value.ID, bool, []value.ID) (value.ID, error) {
	d.scopeTrace = append(d.scopeTrace, "case region lock")
	return testID(2), d.caseRegionError
}

func (d *reportDesk) ReadRequest(ctx context.Context, actor value.ID, op string, key []byte) (ReadRequestResult, error) {
	d.scopeTrace = append(d.scopeTrace, "receipt lookup")
	return d.desk.ReadRequest(ctx, actor, op, key)
}

func (d *reportDesk) ReportDetail(context.Context, value.ID) (moderation.StaffReportDetailResult, error) {
	if d.messageID.Valid {
		return moderation.StaffReportDetailResult{Type: "message", Target: d.messageID}, nil
	}
	return moderation.StaffReportDetailResult{Type: "case"}, nil
}

func (d *reportDesk) LatestAppeal(context.Context, value.ID) (moderation.StaffLatestAppealResult, error) {
	if d.appealStatus != "" {
		return moderation.StaffLatestAppealResult{Status: d.appealStatus}, nil
	}
	return moderation.StaffLatestAppealResult{}, value.ErrMissing
}

func (d *reportDesk) DecideReport(_ context.Context, p moderation.DecideReportParams) (moderation.ReportDecision, error) {
	d.decisions++
	return moderation.ReportDecision{ID: testID(7), Report: p.Report, Actor: p.Actor, Action: p.Action}, nil
}

func (d *reportDesk) ReadDecision(_ context.Context, id, report value.ID) (moderation.ReportDecision, error) {
	d.replays++
	return moderation.ReportDecision{ID: id, Report: report}, nil
}

func (d *reportDesk) DecideAppeal(context.Context, moderation.DecideAppealParams) (moderation.AppealDecision, error) {
	d.appeals++
	return moderation.AppealDecision{ID: testID(8)}, nil
}

func (d *reportDesk) ReadAppealDecision(_ context.Context, appeal, report value.ID) (moderation.AppealDecision, error) {
	d.appealReplays++
	return moderation.AppealDecision{ID: appeal}, nil
}

func (d *reportDesk) QueueReportReply(context.Context, moderation.QueueReportReplyParams) (moderation.ReportReply, error) {
	d.replies++
	return moderation.ReportReply{ID: testID(9)}, nil
}

func (d *reportDesk) FindReportReply(_ context.Context, notice, reporter, report value.ID) (moderation.ReportReply, error) {
	d.replyReplays++
	return moderation.ReportReply{ID: notice}, nil
}

func TestStaffReports(t *testing.T) {
	d := &reportDesk{}
	s := Reviews{Access: testAccess(), Work: inMemory[ReviewsStore](d)}
	ctx, c, id := t.Context(), signedIn(), testID(4)
	if page, err := s.ListReports(ctx, c, ""); err != nil || len(page.Items) != 1 {
		t.Fatal(err)
	}
	if item, err := s.ReportDetail(ctx, c, id); err != nil || item.Type != "case" || item.Appeal != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"reply_report", "reply_report", "decide_report", "decide_report", "decide_appeal", "decide_appeal"} {
		in := ReportInput{Action: "dismiss", Key: "reports.received"}
		if op == "decide_appeal" {
			in.Action = "reopen_review"
		}
		if _, err := s.ApplyReportAction(ctx, c, id, op, request(op), in); err != nil {
			t.Fatal(op, err)
		}
	}
	if d.appeals != 1 || d.appealReplays != 1 || d.decisions != 1 || d.replays != 1 || d.replies != 1 || d.replyReplays != 1 {
		t.Fatal("report decisions or replies diverged")
	}
}

func TestStaffReportCaseScopeRecheckPrecedesReplay(t *testing.T) {
	d := &reportDesk{}
	s := Reviews{Access: testAccess(), Work: inMemory[ReviewsStore](d)}
	id, key := testID(4), request("decide_report")
	run := func() error {
		_, err := s.ApplyReportAction(t.Context(), signedIn(), id, "decide_report", key, ReportInput{Action: "uphold"})
		return err
	}
	if err := run(); err != nil || !slices.Equal(d.scopeTrace, []string{"report lock", "case region lock", "receipt lookup"}) {
		t.Fatalf("wrong review order: %v, %v", err, d.scopeTrace)
	}
	originalReceipt := d.receipt
	d.scopeTrace = nil
	d.caseRegionError = value.ErrMissing
	if err := run(); err != ErrStaffNotFound || !slices.Equal(d.scopeTrace, []string{"report lock", "case region lock"}) ||
		d.replays != 0 || d.decisions != 1 || d.receipt != originalReceipt ||
		d.actions() != "moderate,deny_access" {
		t.Fatalf("missing current case scope must deny before replay: %v, %v, %s", err, d.scopeTrace, d.actions())
	}
}
