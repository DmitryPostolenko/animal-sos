package contract

import (
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type ReportFields struct {
	ID       value.ID  `json:"id"`
	Region   value.ID  `json:"region_id"`
	Type     string    `json:"target_type"`
	Target   value.ID  `json:"target_id"`
	Category string    `json:"category"`
	Status   string    `json:"status"`
	Created  time.Time `json:"created_at"`
}

type ReportSummary struct {
	ReportFields
	Appeal *string `json:"appeal_status"`
}

type StaffReportPageParams struct {
	GlobalScope bool
	Regions     []value.ID
	RegionID    value.ID
	Status      string
	Kind        string
	State       string
	After       value.ID
	Limit       int
}

type StaffReportCaseResult struct {
	ID       value.ID
	Region   value.ID
	Owner    value.ID
	Decision value.ID
	Status   string
	CaseID   value.ID
}

type StaffReportDetailResult struct {
	Type        string
	Target      value.ID
	Category    string
	Created     time.Time
	Explanation *string
}

type StaffLatestAppealResult struct {
	ID          value.ID
	Status      string
	Explanation string
	Created     time.Time
}

// ErrDecisionNotAllowed is returned before any storage change.
var ErrDecisionNotAllowed = errors.New("TRANSITION_NOT_ALLOWED")

type DecideReportParams struct {
	Report, Reporter, Actor value.ID
	Status, Action, Reason  string
}

type ReportDecision struct {
	ID      value.ID
	Report  value.ID
	Status  string
	Action  string
	Actor   value.ID
	Decided time.Time
}

type DecideAppealParams struct {
	Report, Decision, Actor value.ID
	Action, Reason          string
}

type AppealDecision struct {
	ID     value.ID
	Status string
}

// ErrReplyNotAllowed is returned before writing an incompatible reply.
var ErrReplyNotAllowed = errors.New("TRANSITION_NOT_ALLOWED")

type QueueReportReplyParams struct {
	Report, Reporter   value.ID
	Status, MessageKey string
}

type ReportReply struct {
	ID      value.ID
	State   string
	Created time.Time
}
