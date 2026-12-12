package command

import (
	"context"
	"crypto/hmac"
	"encoding/json"
	"time"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

// Fields and order form the request digest.
type Input struct {
	ContentType      string
	ByteSize         int64
	Sensitivity      string
	SuspectedCruelty bool
}

type State struct {
	ID              value.ID `json:"id"`
	ProcessingState string   `json:"processing_state"`
	ModerationState string   `json:"moderation_state"`
	Sensitivity     string   `json:"sensitivity"`
}

type Reservation struct {
	ID      value.ID
	Raw     string
	Expires time.Time
}

type Ticket struct {
	ID      value.ID
	URL     string
	Expires time.Time
}

type ReserveInput struct {
	Case, Owner value.ID
	Input       Input
	Key, Digest []byte
	Raw         string
}

type Uploads interface {
	application.Session
	application.Counter
	Reporter(ctx context.Context, id, owner value.ID) (bool, error)
	Quota(context.Context, value.ID) (int, int64, error)
	Previous(context.Context, value.ID, []byte) (Reservation, []byte, bool, error)
	Create(context.Context, ReserveInput) (Reservation, error)
	Schedule(context.Context, Reservation, value.ID, value.ID) error
}

type Reserve struct {
	Work application.Work[Uploads]
	application.Limits
	Enabled bool
	NewID   application.NewID
	Sign    func(context.Context, string, string, int64, time.Time) (string, error)
}

type quotaReader interface {
	Quota(context.Context, value.ID) (int, int64, error)
}

func checkQuota(ctx context.Context, s quotaReader, id value.ID, count int, size int64) error {
	used, total, err := s.Quota(ctx, id)
	if err != nil {
		return err
	}
	if used+count > 3 || total+size > 3*application.MaxUploadBytes {
		return application.ErrQuota
	}
	return nil
}

func (s Reserve) Execute(ctx context.Context, c identity.Credentials, id value.ID, key string, in Input) (Ticket, error) {
	hash := s.Digest("media-create-key", []byte(key))
	body, err := json.Marshal(in)
	if err != nil {
		return Ticket{}, err
	}
	digest := s.Digest("media-create-command", append(id.Bytes[:16:16], body...))
	var u Reservation
	err = application.Authorized(ctx, s.Work, c, func(ctx context.Context, r Uploads, user identity.Session) error {
		owner := user.Account
		active, err := r.Reporter(ctx, id, owner)
		if err != nil {
			return err
		}
		if !active {
			return application.ErrMissing
		}
		if !s.Enabled {
			return application.ErrReadOnly
		}
		previous, stored, live, err := r.Previous(ctx, owner, hash)
		if err != nil {
			return err
		}
		if previous.ID.Valid {
			if !hmac.Equal(digest, stored) {
				return application.ErrReused
			}
			if !live {
				return application.ErrExpired
			}
			u = previous
			return nil
		}
		if err = checkQuota(ctx, r, id, 1, in.ByteSize); err != nil {
			return err
		}
		if err = s.Rate(ctx, r, owner, "create", 12); err != nil {
			return err
		}
		u, err = r.Create(ctx, ReserveInput{Case: id, Owner: owner, Input: in, Key: hash, Digest: digest, Raw: "quarantine/" + s.NewID().String()})
		if err != nil {
			return err
		}
		return r.Schedule(ctx, u, owner, id)
	})
	if err != nil {
		return Ticket{}, err
	}
	url, err := s.Sign(ctx, u.Raw, in.ContentType, in.ByteSize, u.Expires)
	if err != nil {
		return Ticket{}, err
	}
	return Ticket{ID: u.ID, Expires: u.Expires.UTC(), URL: url}, nil
}
