package application

import (
	"context"

	messaging "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	moderation "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/moderation/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type ReviewsStore interface {
	ChangeStore
	LimitWait(context.Context) error
	Reports() moderation.Reports
	ReportMessage() messaging.StaffReportMessage
	LockReportCaseRegion(ctx context.Context, caseID value.ID, globalScope bool, regions []value.ID) (value.ID, error)
}

type Reviews struct {
	Access
	Work Work[ReviewsStore]
}
