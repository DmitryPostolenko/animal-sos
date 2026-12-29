package domain

import "errors"

var ErrGrantChanged = errors.New("assignment changed")

// Only an explicit release identifies an initiator. Revocations use
// their own handoff rules regardless of the free-text release reason.
type ReleaseInitiator uint8

const (
	AutomaticRelease ReleaseInitiator = iota
	ResponderRelease
	StaffRelease
)

// Release describes an end that reopens a case. Replacement and terminal
// closure end grants without reopening or starting another dispatch.
type Release struct {
	Reason    string
	Notices   []string
	Handoff   bool
	Initiator ReleaseInitiator
}

func RequestedRelease(reason string) Release {
	return Release{Reason: reason, Notices: []string{"case_assignment_released"}}
}

type Revocation uint8

const (
	Blocked Revocation = iota + 1
	EligibilityLost
	Suspended
	Deletion
	Hidden
)

// Revocation never interprets a reason supplied by a responder or staff member.
func (cause Revocation) Release() (Release, error) {
	switch cause {
	case Blocked:
		return Release{Reason: "participant_block", Notices: []string{"operator_case_blocked"}, Handoff: true}, nil
	case EligibilityLost:
		return Release{Reason: "eligibility_changed", Notices: []string{"case_assignment_released", "operator_eligibility_changed"}, Handoff: true}, nil
	case Suspended, Deletion:
		reason := "participant_suspended"
		if cause == Deletion {
			reason = "deletion_requested"
		}
		change := RequestedRelease(reason)
		change.Handoff = true
		return change, nil
	case Hidden:
		// Moderation queues the handoff after updating visibility and location.
		return RequestedRelease("case_visibility_moderated"), nil
	default:
		return Release{}, ErrTransition
	}
}

func (c Case) CheckRelease(active *Assignment, actor ID, listed bool, expected int64) error {
	if active == nil || active.Responder != actor {
		if !listed || !c.VisibleForClaim() {
			return ErrHidden
		}
		return ErrIneligible
	}
	if c.Version != expected {
		return ErrVersion
	}
	if !c.Assigned() || c.Version == MaxVersion {
		return ErrTransition
	}
	return nil
}
