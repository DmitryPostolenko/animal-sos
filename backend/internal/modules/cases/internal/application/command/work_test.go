package command

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/application/model"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

var (
	actorID     = value.ID{Bytes: [16]byte{1}, Valid: true}
	caseID      = value.ID{Bytes: [16]byte{2}, Valid: true}
	grantID     = value.ID{Bytes: [16]byte{9}, Valid: true}
	instant     = time.Unix(1770000000, 0).UTC()
	failure     = errors.New("storage failure")
	credentials = identity.Bearer([]string{"Bearer " + strings.Repeat("a", 43)})
)

func work[T any](store T) application.Work[T] {
	return func(ctx context.Context, apply func(context.Context, T) error) error { return apply(ctx, store) }
}

func digest(purpose string, input []byte) []byte { return append([]byte(purpose), input...) }

type accountStore struct {
	authErr, viewErr error
	views            int
}

func (s *accountStore) Account(context.Context, identity.Credentials) (value.ID, error) {
	return actorID, s.authErr
}

func (s *accountStore) Clock(context.Context) (time.Time, error) { return instant, nil }
func (s *accountStore) Participant(_ context.Context, id, actor, assignment value.ID) (model.ParticipantCase, error) {
	s.views++
	if actor != actorID {
		return model.ParticipantCase{}, contract.ErrNotFound
	}
	return model.ParticipantCase{ID: id}, s.viewErr
}

func (s *accountStore) Public(context.Context, value.ID) (*model.PublicCase, error) {
	return &model.PublicCase{ID: caseID}, nil
}

func (s *accountStore) Coverage() geo.Coverage { return s }
func (s *accountStore) Region(context.Context, geo.Point, value.ID) (value.ID, error) {
	return grantID, nil
}

func (s *accountStore) PublicPoint(_ context.Context, _ value.ID, p geo.Point, sensitive bool) (*geo.Point, error) {
	if sensitive {
		return nil, nil
	}
	return &p, nil
}

func TestExecuteDiscardsFailedCommit(t *testing.T) {
	var store accountStore
	failed := func(ctx context.Context, run func(context.Context, *accountStore) error) error {
		if err := run(ctx, &store); err != nil {
			return err
		}
		return failure
	}
	result, err := application.Execute(t.Context(), failed, credentials, true, func(_ context.Context, _ *accountStore, actor value.ID) (value.ID, error) { return actor, nil })
	if result.Valid || err != failure {
		t.Fatal("uncommitted result escaped")
	}
}
