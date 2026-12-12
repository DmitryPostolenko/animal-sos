package contract

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type StaffAssignment struct {
	CaseID, ActorID, ResponderID value.ID
	Status                       string
	Version, ExpectedVersion     int64
	Replace                      bool
}

type LockedCase struct {
	ID                       value.ID
	Status                   string
	Version, ExpectedVersion int64
}

type StaffLifecycle struct {
	Source, Target                                     LockedCase
	Actor                                              value.ID
	Action, Event, Outcome, Note, CancelReason, Reason string
}

// StaffOperations participates in the caller's transaction after authorization.
type StaffOperations interface {
	Revoker
	LockPair(context.Context, value.ID, value.ID) error
	Appoint(context.Context, StaffAssignment) error
	Transition(context.Context, StaffLifecycle) error

	RevokeIncompatible(context.Context, value.ID, value.ID) error
}

type Revoker interface {
	Revoke(context.Context, value.ID, value.ID, value.ID, Revocation, time.Time) error
}

type Revocation string

const (
	ParticipantSuspended Revocation = "suspension"
	DeletionRequested    Revocation = "deletion"
	VisibilityModerated  Revocation = "moderation"
)

type Rules interface {
	ValidMilestone(string) bool
	ValidOutcome(string) bool
	ValidStaffCancellation(string) bool
}

// LockForMessage serializes message writes with grant changes.
type LockForMessage func(context.Context, value.ID) error
