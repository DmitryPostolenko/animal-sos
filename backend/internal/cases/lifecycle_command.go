package cases

import (
	"context"
	"strings"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/cases/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/identity"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
)

func parseLifecycleCommand(raw []byte, operation string) (lifecycleCommand, bool) {
	var command lifecycleCommand
	var note *string
	switch operation {
	case progressCommand:
		valid := decodeCreateObject(raw, map[string]createField{"event": {target: &command.Event}})
		return command, valid && ValidMilestone(command.Event)
	case completeCommand:
		if !decodeCreateObject(raw, map[string]createField{
			"outcome":      {target: &command.Outcome},
			"outcome_note": {target: &note},
		}) || !ValidOutcome(command.Outcome) {
			return command, false
		}
	case cancelCommand:
		if !decodeCreateObject(raw, map[string]createField{
			"cancel_reason": {target: &command.Reason},
			"note":          {target: &note, optional: true},
		}) || !domain.ReporterCancellation(command.Reason) || (command.Reason == "other" && note == nil) {
			return command, false
		}
	case reopenRequestCommand:
		if !decodeCreateObject(raw, map[string]createField{
			"reason": {target: &command.Reason}, "note": {target: &note},
		}) || (command.Reason != "help_still_needed" && command.Reason != "outcome_incorrect") {
			return command, false
		}
	}
	if note != nil {
		command.Note = strings.TrimSpace(*note)
		if !validPrivateText(note, 1000) || command.Note == "" {
			return command, false
		}
	}
	return command, true
}

func (s *Handler) changeLifecycle(ctx context.Context, credentials identity.Credentials, ifMatch []string, operation, key string, command lifecycleCommand) (any, error) {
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
	current, err := lockAssignmentCase(ctx, q, command.CaseID)
	if err != nil {
		return nil, err
	}
	at, err := q.CasePublicationClock(ctx)
	if err != nil {
		return nil, err
	}
	ref, err := s.recordLifecycleCommand(ctx, tx, current, actor, operation, key, command, at)
	if err != nil {
		return nil, err
	}
	view, err := lifecycleResponse(ctx, q, command.CaseID, actor, operation, ref)
	if err != nil {
		return nil, err
	}
	return view, tx.Commit(ctx)
}
