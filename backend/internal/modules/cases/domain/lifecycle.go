package domain

import "errors"

var ErrInvalid = errors.New("invalid lifecycle input")

func (c Case) Assigned() bool {
	return c.Status == "accepted" || c.Status == "in_progress"
}

func (c Case) Terminal() bool {
	return c.Status == "completed" || c.Status == "cancelled"
}

func (c Case) CheckVersion(expected int64) error {
	if c.Version != expected {
		return ErrVersion
	}
	if c.Version == MaxVersion {
		return ErrTransition
	}
	return nil
}

type Milestone struct {
	Event, Status, Visibility string
}

func Progress(status, event string) (Milestone, error) {
	switch event {
	case "departed", "arrived":
		return Milestone{event, "in_progress", "public"}, nil
	case "animal_located", "animal_secured", "specialist_requested", "handover_recorded":
		return Milestone{event, status, "participant"}, nil
	default:
		return Milestone{}, ErrInvalid
	}
}

func ValidOutcome(outcome string) bool {
	switch outcome {
	case "assistance_provided", "handed_over", "not_found", "resolved_without_intervention", "deceased", "other":
		return true
	}
	return false
}

func ReporterCancellation(reason string) bool {
	switch reason {
	case "duplicate", "mistake", "withdrawn", "other":
		return true
	}
	return false
}

type Closure struct {
	Status, Outcome, Note, CancelReason, EndReason string
}

func Complete(outcome, note string) (Closure, error) {
	if !ValidOutcome(outcome) || note == "" {
		return Closure{}, ErrInvalid
	}
	return Closure{Status: "completed", Outcome: outcome, Note: note, EndReason: "completed"}, nil
}

// Cancel records an immediate closure only after the caller resolves who
// may cancel. An assigned reporter request must go to review instead.
func Cancel(reason, note string, staff bool) (Closure, error) {
	if !ReporterCancellation(reason) && !(staff && reason == "policy_violation") {
		return Closure{}, ErrInvalid
	}
	return Closure{Status: "cancelled", CancelReason: reason, Note: note, EndReason: "cancelled"}, nil
}

func (c Case) CheckStaffAction(action string, active bool, expected int64, target Case, targetExpected int64) error {
	if c.Version != expected || (action == "merge" && target.Version != targetExpected) {
		return ErrVersion
	}
	if c.Version == MaxVersion || c.Assigned() != active {
		return ErrTransition
	}
	if c.Terminal() != (action == "reopen") {
		return ErrTransition
	}
	switch action {
	case "release", "progress":
		if !active {
			return ErrTransition
		}
	case "merge":
		if target.Version == MaxVersion || !(target.Status == "open" || target.Assigned()) {
			return ErrTransition
		}
	case "complete", "cancel", "reopen":
	default:
		return ErrTransition
	}
	return nil
}
