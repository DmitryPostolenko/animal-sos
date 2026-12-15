package application

import (
	"context"
	"testing"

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
}

func (d *reportDesk) Reports() moderation.Reports     { return d }
func (d *reportDesk) LimitWait(context.Context) error { return nil }
func (d *reportDesk) ReportPage(context.Context, moderation.StaffReportPageParams) ([]moderation.ReportSummary, error) {
	return []moderation.ReportSummary{{}}, nil
}

func (d *reportDesk) ReportCase(_ context.Context, id value.ID, _ bool, _ []value.ID) (moderation.StaffReportCaseResult, error) {
	return moderation.StaffReportCaseResult{ID: id, Owner: testID(5), Status: "pending_review", CaseID: testID(6)}, nil
}

func (d *reportDesk) LockReportCase(context.Context, value.ID, bool, []value.ID) (value.ID, error) {
	return testID(2), nil
}

func (d *reportDesk) ReportDetail(context.Context, value.ID) (moderation.StaffReportDetailResult, error) {
	return moderation.StaffReportDetailResult{Type: "case"}, nil
}

func (d *reportDesk) LatestAppeal(context.Context, value.ID) (moderation.StaffLatestAppealResult, error) {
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
