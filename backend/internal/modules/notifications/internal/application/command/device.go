package command

import (
	"context"
	"time"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type Registration struct {
	DeviceID value.ID
	Platform string
	Locale   string
	Token    string
}

type Binding struct {
	ID        value.ID  `json:"id"`
	DeviceID  value.ID  `json:"device_id"`
	Platform  string    `json:"platform"`
	Locale    string    `json:"locale"`
	State     string    `json:"state"`
	UpdatedAt time.Time `json:"updated_at"`
}

type DeviceStore interface {
	application.Account
	Installation(context.Context, identity.Credentials) (identity.Session, error)
	Lock(context.Context, []byte) error
	Expire(context.Context, []byte) error
	Register(ctx context.Context, session identity.Session, platform, locale string, cipher, digest []byte) (Binding, error)
	Disable(ctx context.Context, actor, id value.ID) (bool, error)
}

type Devices struct {
	Work application.Work[DeviceStore]
	Seal func(value.ID, value.ID, string) ([]byte, []byte)
}

func (s Devices) Bind(ctx context.Context, c identity.Credentials, in Registration) (Binding, error) {
	if s.Seal == nil {
		return Binding{}, application.ErrUnavailable
	}
	var out Binding
	err := s.Work(ctx, func(ctx context.Context, r DeviceStore) error {
		user, err := r.Installation(ctx, c)
		if err != nil {
			return err
		}
		if !user.Account.Valid || !user.Family.Valid || !user.Device.Valid || in.DeviceID != user.Device {
			return application.ErrInstallation
		}
		cipher, digest := s.Seal(user.Account, user.Device, in.Token)
		if err = r.Lock(ctx, digest); err != nil {
			return err
		}
		if err = r.Expire(ctx, digest); err != nil {
			return err
		}
		out, err = r.Register(ctx, user, in.Platform, in.Locale, cipher, digest)
		return err
	})
	if err != nil {
		return Binding{}, err
	}
	out.State = "active"
	return out, nil
}

func (s Devices) Unbind(ctx context.Context, c identity.Credentials, id value.ID) error {
	return application.Authorized(ctx, s.Work, c, func(ctx context.Context, r DeviceStore, actor value.ID) error {
		ok, err := r.Disable(ctx, actor, id)
		if err != nil {
			return err
		}
		if !ok {
			return application.ErrMissing
		}
		return nil
	})
}
