package command

import (
	"context"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

const (
	accessTTL  = 15 * time.Minute
	refreshTTL = 30 * 24 * time.Hour
	replayTTL  = time.Minute
)

type SessionPair struct {
	AccessToken      string    `json:"access_token"`
	AccessExpiresAt  time.Time `json:"access_expires_at"`
	RefreshToken     string    `json:"refresh_token"`
	RefreshExpiresAt time.Time `json:"refresh_expires_at"`
}

type Session struct {
	Family                            value.ID
	AccessDigest, RefreshDigest       []byte
	AccessExpiresAt, RefreshExpiresAt time.Time
}

type SessionWriter interface {
	StoreSession(context.Context, Session) (value.ID, error)
}

type Token func() string

func (token Token) issue(ctx context.Context, r SessionWriter, family value.ID, at time.Time) (SessionPair, value.ID, error) {
	pair := SessionPair{AccessToken: token(), AccessExpiresAt: at.Add(accessTTL), RefreshToken: token(), RefreshExpiresAt: at.Add(refreshTTL)}
	id, err := r.StoreSession(ctx, Session{
		Family: family, AccessDigest: application.TokenDigest(pair.AccessToken), RefreshDigest: application.TokenDigest(pair.RefreshToken),
		AccessExpiresAt: pair.AccessExpiresAt, RefreshExpiresAt: pair.RefreshExpiresAt,
	})
	if err != nil {
		return SessionPair{}, value.ID{}, err
	}
	return pair, id, nil
}

type Binding struct {
	Family, Parent, Child value.ID
	Attempt               []byte
}

type Replay struct {
	Child      value.ID
	Ciphertext []byte
}

type Cipher interface {
	Seal(SessionPair, Binding) ([]byte, error)
	Open([]byte, Binding) (SessionPair, error)
}
