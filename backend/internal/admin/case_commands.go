package admin

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Service) applyCaseAction(
	ctx context.Context,
	credentials staffCredentials,
	cmd staffCaseCommand,
	action string,
	id pgtype.UUID,
	request directoryRequest,
) ([]json.RawMessage, error) {
	var results []json.RawMessage
	err := s.tx(ctx, func(tx pgx.Tx) error {
		actor, err := s.fullStaff(ctx, credentials, tx, true)
		if err != nil {
			return err
		}
		results, err = cmd.execute(ctx, tx, s.caseOps(tx), actor, action, id, request)
		return err
	})
	return results, err
}
