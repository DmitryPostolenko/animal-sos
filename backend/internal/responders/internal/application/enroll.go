package application

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/responders/internal/domain"
)

type EnrollmentStore interface {
	Enroll(context.Context) error
	SetAvailability(context.Context, string) error
	RecordIntent(context.Context, string) error
}

var (
	ErrAreaRequired = errors.New("service area required")
	ErrAreaConflict = errors.New("service area already recorded")
)

func Onboard(ctx context.Context, store EnrollmentStore, request domain.Enrollment, exists bool, status string) error {
	var err error
	switch request.Decide(exists, status) {
	case domain.AreaRequired:
		return ErrAreaRequired
	case domain.AreaConflict:
		return ErrAreaConflict
	case domain.Enroll:
		err = store.Enroll(ctx)
	case domain.Pause:
		err = store.SetAvailability(ctx, "paused")
	case domain.Update:
		err = store.SetAvailability(ctx, *request.Availability)
	}
	if err != nil {
		return err
	}
	return store.RecordIntent(ctx, request.Intent)
}
