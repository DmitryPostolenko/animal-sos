package application

import (
	"context"
	"encoding/json"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

func (s Casework) ApplyCaseAction(
	ctx context.Context,
	credentials Credentials,
	cmd StaffCaseCommand,
	action string,
	id value.ID,
	request Request,
) ([]json.RawMessage, error) {
	var results []json.RawMessage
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
