package application

import (
	"context"

	notices "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type OperationsStore interface {
	ChangeStore
	Jobs() notices.Jobs
	LockTask(ctx context.Context, targetID value.ID, globalScope bool, regions []value.ID) (OperatorTask, error)

	ResolveTask(ctx context.Context, id value.ID) error
	TaskPage(ctx context.Context, p TaskPageParams) ([]OperatorTask, error)
}

type Operations struct {
	Access
	Work Work[OperationsStore]
}
