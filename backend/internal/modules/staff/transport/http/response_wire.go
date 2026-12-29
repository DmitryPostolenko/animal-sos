package transport

import (
	"time"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	moderation "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/contract"
	verification "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type pageResponse[T any] struct {
	Items      []T     `json:"items"`
	NextCursor *string `json:"next_cursor"`
}

func presentPage[T any](result application.DirectoryPage[T]) pageResponse[T] {
	return pageResponse[T](result)
}

func mapItems[T, U any](items []T, present func(T) U) []U {
	if items == nil {
		return nil
	}
	out := make([]U, len(items))
	for i, item := range items {
		out[i] = present(item)
	}
	return out
}

type roleScopeResponse struct {
	Role     string   `json:"role"`
	RegionID value.ID `json:"region_id"`
}

type auditEventResponse struct {
	ID         value.ID   `json:"id"`
	ActorID    value.ID   `json:"actor_id"`
	Action     string     `json:"action"`
	TargetType string     `json:"target_type"`
	TargetID   value.ID   `json:"target_id"`
	RegionID   value.ID   `json:"region_id"`
	Reason     *string    `json:"reason"`
	RequestID  value.ID   `json:"request_id"`
	CreatedAt  *time.Time `json:"created_at"`
}

type staffHistoryResponse struct {
	View string `json:"view"`
	pageResponse[cases.StaffHistoryEntry]
}

type moderationAccountResponse struct {
	ID          value.ID   `json:"id"`
	Status      string     `json:"status"`
	DisplayName *string    `json:"display_name"`
	Locale      *string    `json:"locale"`
	CreatedAt   *time.Time `json:"created_at"`
}

type moderateMessageResponse struct {
	ID        value.ID   `json:"id"`
	State     string     `json:"state"`
	UpdatedAt *time.Time `json:"updated_at"`
}

type reportMessageResponse struct {
	ID        value.ID  `json:"message_id"`
	PlainText string    `json:"plain_text"`
	SentAt    time.Time `json:"sent_at"`
}

type operationsSummaryResponse struct {
	FailedJobs               int64                       `json:"failed_jobs"`
	UndeliveredNotifications int64                       `json:"undelivered_notifications"`
	OldestPendingJobDueAt    *time.Time                  `json:"oldest_pending_job_due_at"`
	NotificationBacklog      notificationBacklogResponse `json:"notification_backlog"`
}

type notificationBacklogResponse struct {
	ObservedAt           time.Time `json:"observed_at"`
	DueJobs              int64     `json:"due_jobs"`
	OldestOverdueSeconds int64     `json:"oldest_overdue_seconds"`
	WarningJobs          int64     `json:"warning_jobs"`
	WarningSeconds       int64     `json:"warning_seconds"`
	Warning              bool      `json:"warning"`
}

type operatorTaskResponse struct {
	ID        value.ID   `json:"id"`
	RegionID  value.ID   `json:"region_id"`
	Kind      string     `json:"kind"`
	CaseID    value.ID   `json:"case_id"`
	CreatedAt *time.Time `json:"created_at"`
	DueAt     *time.Time `json:"due_at"`
	State     string     `json:"state"`
}

type reportAppealResponse struct {
	ID          value.ID  `json:"id"`
	Status      string    `json:"status"`
	Explanation string    `json:"explanation"`
	Created     time.Time `json:"created_at"`
}

type reportDetailResponse struct {
	moderation.ReportFields
	Owner       value.ID              `json:"reporter_id"`
	Explanation *string               `json:"explanation"`
	Appeal      *reportAppealResponse `json:"appeal"`
}

type reportDecisionResponse struct {
	ID      value.ID  `json:"id"`
	Report  value.ID  `json:"report_id"`
	Status  string    `json:"status"`
	Action  string    `json:"action"`
	Actor   value.ID  `json:"actor_id"`
	Decided time.Time `json:"decided_at"`
}

type appealResponse struct {
	ID     value.ID `json:"id"`
	Status string   `json:"status"`
}

type reportReplyResponse struct {
	ID      value.ID  `json:"id"`
	State   string    `json:"state"`
	Created time.Time `json:"created_at"`
}

type responderAreaRequestResponse struct {
	ID         value.ID  `json:"id"`
	AreaCenter geo.Point `json:"area_center"`
	RadiusM    int       `json:"radius_m"`
}

type staffResponderResponse struct {
	verification.StaffResponderSummary
	DisplayName          string                        `json:"display_name"`
	OrganizationName     *string                       `json:"organization_name"`
	AreaCenter           *geo.Point                    `json:"area_center"`
	RadiusM              *int                          `json:"radius_m"`
	ApprovedCapabilities []string                      `json:"approved_capabilities"`
	Availability         string                        `json:"availability"`
	RequestedArea        *responderAreaRequestResponse `json:"requested_area"`
}

type staffVerificationContactResponse struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

type responderReviewResponse struct {
	Responder staffResponderResponse `json:"responder"`
	Review    verification.Review    `json:"review"`
}

type roleGrantResponse struct {
	ID         value.ID   `json:"id"`
	UserID     value.ID   `json:"user_id"`
	Role       string     `json:"role"`
	RegionID   value.ID   `json:"region_id"`
	AssignedAt *time.Time `json:"assigned_at"`
	RevokedAt  *time.Time `json:"-"`
}

func presentAudit(event application.AuditEvent) auditEventResponse { return auditEventResponse(event) }
func presentRole(role application.RoleScope) roleScopeResponse     { return roleScopeResponse(role) }
func presentTask(task application.OperatorTask) operatorTaskResponse {
	return operatorTaskResponse(task)
}

func presentResponder(in application.StaffResponderDetail) staffResponderResponse {
	return staffResponderResponse{
		StaffResponderSummary: in.StaffResponderSummary, DisplayName: in.DisplayName, OrganizationName: in.OrganizationName,
		AreaCenter: in.AreaCenter, RadiusM: in.RadiusM, ApprovedCapabilities: in.ApprovedCapabilities,
		Availability: in.Availability, RequestedArea: (*responderAreaRequestResponse)(in.RequestedArea),
	}
}

func presentReportAction(result any) any {
	switch v := result.(type) {
	case application.ReportDecision:
		return reportDecisionResponse(v)
	case application.AppealReceipt:
		return appealResponse(v)
	case application.ReportReply:
		return reportReplyResponse(v)
	default:
		return nil
	}
}

func unchangedCaseDetail(detail cases.StaffCaseDetail) cases.StaffCaseDetail { return detail }

func presentStaffHistory(page application.StaffHistoryPage) staffHistoryResponse {
	return staffHistoryResponse{View: page.View, pageResponse: presentPage(page.DirectoryPage)}
}

func presentModerationAccount(account application.ModerationAccount) moderationAccountResponse {
	return moderationAccountResponse{
		ID: account.ID, Status: account.Status, DisplayName: account.DisplayName, Locale: account.Locale, CreatedAt: account.CreatedAt,
	}
}
