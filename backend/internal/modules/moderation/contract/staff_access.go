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
	InsertDecision(ctx context.Context, id value.ID, action string, actor value.ID, reason string) (value.ID, error)
	DecideReport(ctx context.Context, id value.ID, action string, decisionID value.ID) error
	SendDecision(ctx context.Context, owner value.ID, id value.ID) error
	ReadDecision(ctx context.Context, id value.ID, reportID value.ID) (StaffReadDecisionResult, error)
	LockAppeal(ctx context.Context, replay value.ID, id value.ID) (StaffLockAppealResult, error)
	DecideAppeal(ctx context.Context, p StaffDecideAppealParams) (StaffDecideAppealResult, error)
	ApplyAppeal(ctx context.Context, id value.ID) error
	FindReportReply(ctx context.Context, replay value.ID, owner value.ID, id value.ID) (StaffFindReportReplyResult, error)
	InsertReportReply(ctx context.Context, owner value.ID, id value.ID, key string) (StaffInsertReportReplyResult, error)
}
