package application

import (
	"context"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

func (s Casework) ApplyCaseAction(
	ctx context.Context,
	credentials Credentials,
	cmd StaffCaseCommand,
	action string,
	id value.ID,
	request Request,
) ([]cases.StaffCaseDetail, error) {
	var results []cases.StaffCaseDetail
	err := s.Work(ctx, func(ctx context.Context, tx CaseworkStore) error {
		actor, err := s.fullStaff(ctx, credentials, tx, true)
		if err != nil {
			return err
		}
		results, err = cmd.execute(ctx, tx, tx.Lifecycle(), actor, action, id, request)
		return err
	})
	return results, err
}
