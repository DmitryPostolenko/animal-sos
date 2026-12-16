package command

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"

	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type State struct {
	Region   value.ID
	Status   string
	Ordinary bool
}

type Store interface {
	application.Reader
	Previous(context.Context, value.ID, string, []byte) ([]byte, error)
	Save(context.Context, value.ID, string, []byte, []byte) error
	Lock(context.Context, value.ID) (*State, error)
	Area(context.Context, value.ID, geo.Point, int32) (bool, error)
	Submit(context.Context, value.ID, Submission) error
	Update(context.Context, value.ID, Patch) error
	Enroll(context.Context, value.ID, Onboarding) error
	Intent(context.Context, value.ID, string) error
}

type Profiles struct {
	Work application.Work[Store]
	Key  [32]byte
}

func (s Profiles) Apply(ctx context.Context, c identity.Credentials, key string, in Submission) (application.Profile, error) {
	return s.execute(ctx, c, key, "apply", in.fingerprintJSON, in.apply)
}

func (s Profiles) Patch(ctx context.Context, c identity.Credentials, key string, in Patch) (application.Profile, error) {
	return s.execute(ctx, c, key, "update_profile", in.fingerprintJSON, in.apply)
}

func (s Profiles) Onboard(ctx context.Context, c identity.Credentials, key string, in Onboarding) (application.Profile, error) {
	return s.execute(ctx, c, key, "pilot_onboarding", in.fingerprintJSON, in.apply)
}

type change func(context.Context, Store, value.ID, *State) error

func (s Profiles) execute(ctx context.Context, c identity.Credentials, key, operation string, encode func() ([]byte, error), apply change) (application.Profile, error) {
	return application.Execute(ctx, s.Work, c, func(ctx context.Context, r Store, actor value.ID) error {
		data, err := encode()
		if err != nil {
			return err
		}
		keyHash, bodyHash := s.digest("request-key", []byte(key)), s.digest("command", data)
		previous, err := r.Previous(ctx, actor, operation, keyHash)
		if err != nil {
			return err
		}
		if previous != nil {
			if !hmac.Equal(previous, bodyHash) {
				return application.ErrReused
			}
			return nil
		}
		state, err := r.Lock(ctx, actor)
		if err != nil {
			return err
		}
		if err = apply(ctx, r, actor, state); err != nil {
			return err
		}
		return r.Save(ctx, actor, operation, keyHash, bodyHash)
	})
}

func (s Profiles) digest(purpose string, value []byte) []byte {
	mac := hmac.New(sha256.New, s.Key[:])
	mac.Write([]byte("responder-" + purpose + "-v1"))
	mac.Write([]byte{0})
	mac.Write(value)
	return mac.Sum(nil)
}
