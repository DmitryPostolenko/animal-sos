package command

import (
	"context"
	"time"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type Descriptor struct {
	Kind        string    `json:"kind"`
	GetURL      string    `json:"get_url,omitempty"`
	Expires     time.Time `json:"expires_at"`
	ContentType string    `json:"content_type"`
}

type Grant struct {
	Family, ID, Assignment value.ID
	Rendition              string
	Acknowledged           bool
	Expires                time.Time
}

type Grants interface {
	application.Resolver
	application.Counter
	Grant(context.Context, Grant) (bool, error)
}

type Open struct {
	Work application.Work[Grants]
	application.Limits
	Now  func() time.Time
	Sign func(context.Context, string, time.Time) (string, error)
}

func (s Open) Execute(ctx context.Context, c identity.Credentials, id value.ID, rendition string, ack bool) (Descriptor, error) {
	out := Descriptor{ContentType: "image/jpeg"}
	err := application.Authorized(ctx, s.Work, c, func(ctx context.Context, r Grants, user identity.Session) error {
		item, err := r.Resolve(ctx, user.Account, id)
		if err != nil {
			return err
		}
		if item.State != "ready" {
			return application.ErrMediaNotReady
		}
		if item.Warning && !ack {
			return application.ErrWarningRequired
		}
		key, err := item.Key(rendition)
		if err != nil {
			return err
		}
		if err = s.Rate(ctx, r, user.Account, "access", 30); err != nil {
			return err
		}
		out.Expires = s.Now().UTC().Truncate(time.Second).Add(domain.ReadTTL)
		if !item.Stream {
			out.Kind = "signed_get"
			out.GetURL, err = s.Sign(ctx, key, out.Expires)
			return err
		}
		ok, err := r.Grant(ctx, Grant{Family: user.Family, ID: id, Assignment: item.Assignment, Rendition: rendition, Acknowledged: ack, Expires: out.Expires})
		if err != nil {
			return err
		}
		if !ok {
			return application.ErrConflictingGrant
		}
		out.Kind = "authorized_stream"
		return nil
	})
	if err != nil {
		return Descriptor{}, err
	}
	return out, nil
}
