package command

import (
	"context"
	"errors"
	"time"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type Source struct {
	Case                   value.ID
	Raw, MIME, Sensitivity string
	Size                   int64
}

type Snapshot struct {
	Source
	State                  State
	Active, Live, Attached bool
}

type Completions interface {
	application.Session
	application.Counter
	quotaReader
	Inspect(ctx context.Context, id, owner value.ID) (Snapshot, error)
	Conflicts(context.Context, value.ID, []byte, value.ID) (bool, error)
	Recorded(context.Context, value.ID, []byte, value.ID) (bool, error)
	Record(context.Context, value.ID, []byte, value.ID) error
	Stage(context.Context, string, value.ID, value.ID) error
	Retain(context.Context, string, time.Duration) error
	Attach(ctx context.Context, id, owner value.ID, src Source, key string) (State, error)
}

type Complete struct {
	Work application.Work[Completions]
	application.Limits
	Enabled bool
	NewID   application.NewID
	Objects application.ObjectStore
}

func (s Complete) Execute(ctx context.Context, c identity.Credentials, id value.ID, key string) (State, error) {
	k := s.Digest("media-complete-key", []byte(key))
	candidate := "accepted/" + s.NewID().String()
	var expected Source
	var result State
	err := application.Authorized(ctx, s.Work, c, func(ctx context.Context, r Completions, user identity.Session) error {
		owner := user.Account
		b, err := inspect(ctx, r, id, owner, k)
		if err != nil {
			return err
		}
		if b.State.ID.Valid {
			result = b.State
			if !s.Enabled {
				return nil
			}
			return s.record(ctx, r, owner, id, k)
		}
		if !s.Enabled {
			return application.ErrReadOnly
		}
		expected = b.Source
		if err = s.Rate(ctx, r, owner, "complete", 30); err != nil {
			return err
		}
		return r.Stage(ctx, candidate, owner, b.Case)
	})
	if err != nil {
		return State{}, err
	}
	if result.ID.Valid {
		return result, nil
	}
	if err = s.copy(ctx, expected, candidate); err != nil {
		return State{}, err
	}

	// Quarantine is mutable. Only attach the immutable candidate if the
	// locked source is unchanged and no concurrent completion won.
	err = application.Authorized(ctx, s.Work, c, func(ctx context.Context, r Completions, user identity.Session) error {
		owner := user.Account
		b, err := inspect(ctx, r, id, owner, k)
		if err != nil {
			return err
		}
		result = b.State
		if !result.ID.Valid {
			if b.Source != expected {
				return application.ErrMissing
			}
			if err = checkQuota(ctx, r, b.Case, 0, 0); err != nil {
				return err
			}
			if err = r.Retain(ctx, candidate, 24*time.Hour); err != nil {
				return err
			}
			result, err = r.Attach(ctx, id, owner, b.Source, candidate)
			if err != nil {
				return err
			}
		}
		return s.record(ctx, r, owner, id, k)
	})
	if err != nil {
		return State{}, err
	}
	return result, nil
}

func (s Complete) copy(ctx context.Context, src Source, key string) error {
	data, err := s.Objects.Read(ctx, src.Raw, src.Size)
	if errors.Is(err, contract.ErrObjectMissing) {
		return application.ErrUnavailableObject
	}
	if errors.Is(err, contract.ErrObjectTooLarge) {
		return application.ErrInvalid
	}
	if err != nil {
		return err
	}
	if int64(len(data)) != src.Size {
		return application.ErrInvalid
	}
	return s.Objects.PutImmutable(ctx, key, src.MIME, data)
}

func inspect(ctx context.Context, r Completions, id, owner value.ID, k []byte) (Snapshot, error) {
	b, err := r.Inspect(ctx, id, owner)
	if err != nil {
		return Snapshot{}, err
	}
	if b.Attached && !b.State.ID.Valid || b.State.ProcessingState == "deleted" || b.State.ModerationState == "blocked" {
		return Snapshot{}, application.ErrMissing
	}
	conflict, err := r.Conflicts(ctx, owner, k, id)
	if err != nil {
		return Snapshot{}, err
	}
	if conflict {
		return Snapshot{}, application.ErrReused
	}
	if !b.State.ID.Valid {
		if !b.Active {
			return Snapshot{}, application.ErrMissing
		}
		if !b.Live {
			return Snapshot{}, application.ErrExpired
		}
	}
	return b, nil
}

func (s Complete) record(ctx context.Context, r Completions, owner, id value.ID, k []byte) error {
	exists, err := r.Recorded(ctx, owner, k, id)
	if err != nil || exists {
		return err
	}
	if err = s.Rate(ctx, r, owner, "completion-key", 30); err != nil {
		return err
	}
	return r.Record(ctx, owner, k, id)
}
