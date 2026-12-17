package model

import (
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type Page[T any] struct {
	Items      []T
	NextCursor *string
}

type Position struct {
	ID        value.ID
	UpdatedAt time.Time
}

type Grant struct {
	Reporter     bool
	AssignmentID value.ID
}

type Former struct {
	AssignmentID value.ID
	Case         ClosedCase
	Event        SafeEvent
	UpdatedAt    time.Time
}

type Detail interface{ caseDetail() }

func (ParticipantCase) caseDetail() {}
func (PublicCase) caseDetail()      {}
func (ClosedCase) caseDetail()      {}
