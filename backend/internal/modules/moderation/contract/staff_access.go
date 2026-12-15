package contract

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// Review is bound to the caller transaction after staff authorization.
type Review interface {
	Accounts
	Content
	Reports
}

type Accounts interface {
	LockModerationAccount(ctx context.Context, id value.ID) (StaffLockModerationAccountResult, error)
	AccountRegion(ctx context.Context, id value.ID, operational bool, globalScope bool, regions []value.ID) (value.ID, error)
	ContactEmail(ctx context.Context, id value.ID) (string, error)
	BlockPage(ctx context.Context, p StaffBlockPageParams) ([]StaffBlock, error)
	ChangeUserStatus(ctx context.Context, id value.ID, status string, region value.ID) error
	CheckStaffGrants(ctx context.Context, id value.ID) (StaffCheckStaffGrantsResult, error)
	CoordinatedCases(ctx context.Context, target value.ID) ([]ModerationHandoff, error)
	FindNotice(ctx context.Context, notice value.ID, id value.ID) (*time.Time, error)
	InsertNotice(ctx context.Context, id value.ID, key string) (StaffInsertNoticeResult, error)
}

type Content interface {
	MediaReviewPage(ctx context.Context, p StaffMediaReviewPageParams) ([]StaffMediaReviewItem, error)
	LockReviewMedia(ctx context.Context, id value.ID, caseID value.ID) (StaffLockReviewMediaResult, error)
	ApplyMediaDecision(ctx context.Context, id value.ID, moderation string, sensitivity string) (StaffApplyMediaDecisionResult, error)
	LockMessage(ctx context.Context, id value.ID, caseID value.ID) (StaffLockMessageResult, error)
	ModerateMessage(ctx context.Context, id value.ID, next string) (StaffModerateMessageResult, error)
	ContentCase(ctx context.Context, id value.ID, kind string) (value.ID, error)
	CancelMessageJobs(ctx context.Context, eventID value.ID) error
	RemoveMessageNotifications(ctx context.Context, eventID value.ID) error
}

type Reports interface {
	ReportPage(ctx context.Context, p StaffReportPageParams) ([]ReportSummary, error)
	ReportCase(ctx context.Context, id value.ID, globalScope bool, regions []value.ID) (StaffReportCaseResult, error)
	LockReportCase(ctx context.Context, caseID value.ID, globalScope bool, regions []value.ID) (value.ID, error)
	ReportDetail(ctx context.Context, id value.ID) (StaffReportDetailResult, error)
	LatestAppeal(ctx context.Context, id value.ID) (StaffLatestAppealResult, error)
	// DecideReport uses the current facts locked by ReportCase in this transaction.
	DecideReport(ctx context.Context, p DecideReportParams) (ReportDecision, error)
	ReadDecision(ctx context.Context, id value.ID, reportID value.ID) (ReportDecision, error)
	// DecideAppeal uses the current decision ID from the report locked by ReportCase.
	DecideAppeal(ctx context.Context, p DecideAppealParams) (AppealDecision, error)
	ReadAppealDecision(ctx context.Context, appeal value.ID, report value.ID) (AppealDecision, error)
	FindReportReply(ctx context.Context, notice value.ID, reporter value.ID, report value.ID) (ReportReply, error)
	// QueueReportReply uses the reporter and status of the report locked by ReportCase.
	QueueReportReply(ctx context.Context, p QueueReportReplyParams) (ReportReply, error)
}
