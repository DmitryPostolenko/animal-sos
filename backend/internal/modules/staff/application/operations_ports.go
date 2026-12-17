package application

import (
	"context"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	notices "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type OperationsStore interface {
	ChangeStore
	Jobs() notices.Jobs
	CaseOutbox() cases.OutboxRequeuer
	LockJobCase(ctx context.Context, caseID value.ID, globalScope bool, regions []value.ID) (value.ID, error)
	LockTask(ctx context.Context, targetID value.ID, globalScope bool, regions []value.ID) (OperatorTask, error)
	TaskResolver() cases.OperatorTaskResolver
	TaskPage(ctx context.Context, p TaskPageParams) ([]OperatorTask, error)
}

type Operations struct {
	Access
	Work Work[OperationsStore]
}
