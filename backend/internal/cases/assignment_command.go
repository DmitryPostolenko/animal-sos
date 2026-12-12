package cases

import (
	"context"
	"net/http"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
)

var (
	// ErrAssignmentDenied lets staff record an audited eligibility denial.
	ErrAssignmentDenied = &caseProblem{status: http.StatusForbidden, code: "ACCESS_DENIED"}
	alreadyAssigned     = &caseProblem{status: http.StatusConflict, code: "CASE_ALREADY_ASSIGNED"}
)

func (s *Handler) changeAssignment(ctx context.Context, credentials identity.Credentials, ifMatch []string, operation, key string, command assignmentCommand) (any, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if _, err := dbtx.SetLockTimeout(ctx, tx); err != nil {
		return nil, err
	}
	q := sqlc.New(tx)
	actor, err := s.auth.ActiveAccountInTx(ctx, credentials, q)
	if err != nil {
		return nil, err
	}
	command.Version, err = casePatchVersion(ifMatch)
	if err != nil {
		return nil, err
	}
	assignment, replayed, err := s.applyAssignmentCommand(ctx, tx, actor, operation, key, command)
	if err != nil {
		return nil, err
	}
	view, err := assignmentResponse(ctx, q, actor, operation, command.CaseID, assignment, replayed)
	if err != nil {
		return nil, err
	}
	return view, tx.Commit(ctx)
}
