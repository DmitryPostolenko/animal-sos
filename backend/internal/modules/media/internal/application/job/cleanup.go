package job

import (
	"context"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type CleanupQueue interface {
	ClaimCleanup(context.Context, value.ID) (string, bool, error)
	Release(context.Context, string, value.ID) error
}

type Cleanup struct {
	Queue  CleanupQueue
	Delete func(context.Context, string) error
	NewID  application.NewID
}

func (s Cleanup) Next(ctx context.Context) (bool, error) {
	token := s.NewID()
	key, found, err := s.Queue.ClaimCleanup(ctx, token)
	if err != nil || !found {
		return false, err
	}
	remove, cancel := context.WithTimeout(ctx, 30*time.Second)
	err = s.Delete(remove, key)
	cancel()
	if err != nil && !errors.Is(err, contract.ErrObjectMissing) {
		return true, err
	}
	return true, s.Queue.Release(ctx, key, token)
}

type Retention interface {
	Grants(context.Context) error
	StaffGrants(context.Context) error
	Keys(context.Context) error
	Uploads(context.Context) error
	Media(context.Context) error
}

func Prune(ctx context.Context, r Retention) error {
	for _, sweep := range []func(context.Context) error{r.Grants, r.StaffGrants, r.Keys, r.Uploads, r.Media} {
		if err := sweep(ctx); err != nil {
			return err
		}
	}
	return nil
}
