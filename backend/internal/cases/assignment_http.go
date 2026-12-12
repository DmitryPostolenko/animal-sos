package cases

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/gin-gonic/gin"
)

var (
	// ErrAssignmentDenied lets staff record an audited eligibility denial.
	ErrAssignmentDenied = &caseProblem{status: http.StatusForbidden, code: "ACCESS_DENIED"}
	alreadyAssigned     = &caseProblem{status: http.StatusConflict, code: "CASE_ALREADY_ASSIGNED"}
)

func (s *service) claimCase(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	key, ok := readCaseKey(c)
	if !ok || !emptyCaseCommand(c.Request) {
		writeCaseProblem(c, invalidInput)
		return
	}
	s.respondToAssignment(c, claimOperation, key, "")
}

func (s *service) releaseCase(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	raw, key, ok := readCaseCommand(c)
	var reason *string
	if !ok || c.Request.URL.RawQuery != "" || !decodeCreateObject(raw, map[string]createField{"reason": {target: &reason}}) ||
		!validPrivateText(reason, 1000) || strings.TrimSpace(*reason) == "" {
		writeCaseProblem(c, invalidInput)
		return
	}
	s.respondToAssignment(c, releaseOperation, key, strings.TrimSpace(*reason))
}

func (s *service) respondToAssignment(c *gin.Context, operation, key, reason string) {
	id := caseUUID(c.Param("id"))
	if !id.Valid {
		writeCaseProblem(c, invalidInput)
		return
	}
	view, err := s.changeAssignment(c.Request, operation, key, assignmentCommand{CaseID: id, Reason: reason})
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	if view == nil {
		c.Status(http.StatusNoContent)
		return
	}
	c.JSON(http.StatusOK, view)
}

func (s *service) changeAssignment(request *http.Request, operation, key string, command assignmentCommand) (any, error) {
	ctx, cancel := context.WithTimeout(request.Context(), 4*time.Second)
	defer cancel()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout = '1500ms'"); err != nil {
		return nil, err
	}
	q := sqlc.New(tx)
	actor, err := s.auth.ActiveAccountInTx(request.WithContext(ctx), q)
	if err != nil {
		return nil, err
	}
	command.Version, err = casePatchVersion(request.Header.Values("If-Match"))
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

func assignmentProblem(err error) error {
	switch err {
	case domain.ErrGrantChanged:
		return caseAssignmentChanged
	case domain.ErrHidden:
		return notFound
	case domain.ErrIneligible:
		return ErrAssignmentDenied
	case domain.ErrAssigned:
		return alreadyAssigned
	case domain.ErrVersion:
		return versionConflict
	case domain.ErrTransition:
		return transitionNotAllowed
	case domain.ErrReadOnly:
		return readOnly
	default:
		return err
	}
}
