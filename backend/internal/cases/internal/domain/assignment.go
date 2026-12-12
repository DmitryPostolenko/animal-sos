// Package domain contains case rules independent of the transport and database.
package domain

import "errors"

const MaxVersion = 1<<53 - 1

var (
	ErrHidden     = errors.New("case not visible")
	ErrIneligible = errors.New("responder ineligible")
	ErrAssigned   = errors.New("case already assigned")
	ErrVersion    = errors.New("case version changed")
	ErrTransition = errors.New("invalid case transition")
	ErrReadOnly   = errors.New("reports disabled")
)

type ID [16]byte

type Assignment struct {
	ID, Responder ID
}

type Case struct {
	Status  string
	Version int64
}

func (c Case) VisibleForClaim() bool {
	return c.Status == "open" || c.Status == "accepted" || c.Status == "in_progress"
}

// CheckClaim runs after eligibility, so a losing eligible responder sees the
// assignment conflict even when the winner has advanced the version.
func (c Case) CheckClaim(expected int64, active *Assignment) error {
	if active != nil {
		return ErrAssigned
	}
	if c.Version != expected {
		return ErrVersion
	}
	if c.Version == MaxVersion || c.Status != "open" {
		return ErrTransition
	}
	return nil
}

// CheckAppointment distinguishes explicit staff replacement from initial assignment.
func (c Case) CheckAppointment(expected int64, candidate ID, replace bool, active *Assignment) error {
	if active != nil && !replace {
		return ErrAssigned
	}
	if c.Version != expected {
		return ErrVersion
	}
	assigned := c.Status == "accepted" || c.Status == "in_progress"
	if c.Version == MaxVersion || (!assigned && c.Status != "open") || assigned != (active != nil) {
		return ErrTransition
	}
	if active != nil && active.Responder == candidate {
		return ErrAssigned
	}
	return nil
}
