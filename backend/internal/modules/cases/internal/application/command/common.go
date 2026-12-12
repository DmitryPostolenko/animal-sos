package command

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/model"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/domain"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

const requestTTL = 24 * time.Hour

type Policy struct {
	ReportsEnabled                                bool
	TermsVersion, PrivacyVersion, UGCRulesVersion string
}

type ActorStore interface {
	application.Accounts
	Clock(context.Context) (time.Time, error)
}

type ParticipantReader interface {
	Participant(context.Context, value.ID, value.ID, value.ID) (model.ParticipantCase, error)
}

type Coverage interface {
	Coverage() geo.Coverage
}

type ReceiptKey struct {
	Actor value.ID
	Key   []byte
	At    time.Time
}

type Receipt struct {
	CaseID value.ID
	Digest []byte
}

func caseDomainProblem(err error) error {
	switch err {
	case domain.ErrGrantChanged:
		return contract.ErrAssignmentChanged
	case domain.ErrInvalid:
		return contract.ErrInvalid
	case domain.ErrHidden:
		return contract.ErrNotFound
	case domain.ErrIneligible:
		return contract.ErrAssignmentDenied
	case domain.ErrAssigned:
		return contract.ErrAlreadyAssigned
	case domain.ErrVersion:
		return contract.ErrVersionConflict
	case domain.ErrTransition:
		return contract.ErrTransition
	case domain.ErrReadOnly:
		return contract.ErrReadOnly
	default:
		return err
	}
}
