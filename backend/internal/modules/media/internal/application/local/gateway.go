package local

import (
	"context"
	"crypto/hmac"
	"errors"
	"io"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/domain"
)

var (
	ErrForbidden = errors.New("invalid signed object request")
	ErrBody      = errors.New("invalid object length")
	ErrBusy      = errors.New("upload capacity exhausted")
)

type Ticket struct {
	Key       string
	Expires   int64
	Signature []byte
}

// Gateway serves only the local signed-object protocol.
type Gateway struct {
	Now      func() time.Time
	ReadMAC  func(string, int64) []byte
	WriteMAC func(string, string, int64, int64) []byte
	Read     func(context.Context, string, int64) ([]byte, error)
	Write    func(context.Context, string, []byte, int64) error
	Slots    chan struct{}
}

func (g Gateway) Download(ctx context.Context, t Ticket) ([]byte, error) {
	now := g.Now()
	limit := domain.DerivativeLimit(t.Key)
	if limit == 0 || t.Expires <= now.Unix() || t.Expires > now.Add(domain.ReadTTL).Unix() || !hmac.Equal(g.ReadMAC(t.Key, t.Expires), t.Signature) {
		return nil, ErrForbidden
	}
	return g.Read(ctx, t.Key, limit)
}

func (g Gateway) Upload(ctx context.Context, t Ticket, mime string, size int64, body io.Reader) error {
	if !domain.ValidUpload(t.Key, mime, size) || t.Expires <= g.Now().Unix() || !hmac.Equal(g.WriteMAC(t.Key, mime, size, t.Expires), t.Signature) {
		return ErrForbidden
	}
	// Each active request buffers at most one source image.
	select {
	case g.Slots <- struct{}{}:
		defer func() { <-g.Slots }()
	default:
		return ErrBusy
	}
	data, err := io.ReadAll(io.LimitReader(body, size+1))
	if err != nil || int64(len(data)) != size {
		return ErrBody
	}
	return g.Write(ctx, t.Key, data, t.Expires)
}
