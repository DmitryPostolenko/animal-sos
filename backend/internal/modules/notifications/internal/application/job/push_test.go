package job

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type pushRecorder struct {
	item         *PushLease
	target       *Target
	opened, sent int
	status, code string
	delay        time.Duration
}

func (r *pushRecorder) ClaimPush(context.Context, int32, int32) (*PushLease, error) {
	return r.item, nil
}
func (r *pushRecorder) Target(context.Context, PushLease) (*Target, error) { return r.target, nil }
func (r *pushRecorder) CompletePush(_ context.Context, item PushLease, status, code string, delay time.Duration) error {
	if item.Token != r.item.Token {
		return errors.New("lease changed")
	}
	r.status, r.code, r.delay = status, code, delay
	return nil
}
func (r *pushRecorder) Send(_ context.Context, _ string, m domain.PushMessage) domain.PushResult {
	if m.NotificationID != r.target.Notice.String() || m.CaseID != "" {
		return domain.PushResult{Code: "REJECTED"}
	}
	r.sent++
	return domain.PushResult{Code: "THROTTLED", RetryAfter: time.Hour}
}

func TestPush(t *testing.T) {
	r := &pushRecorder{}
	s := Push{Queue: r, Provider: r, Open: func(_, _ value.ID, _ []byte) (string, error) { r.opened++; return "synthetic", nil }}
	if ok, err := s.Next(t.Context()); err != nil || ok {
		t.Fatal("idle delivery")
	}
	r.item = &PushLease{Status: "leased", Expires: time.Now().Add(time.Minute), Attempts: 1, Token: value.ID{Valid: true}}
	if ok, err := s.Next(t.Context()); err != nil || !ok || r.status != "superseded" || r.opened != 0 {
		t.Fatal("stale target opened")
	}
	r.target = &Target{Notice: value.ID{Valid: true}}
	if _, err := s.Next(t.Context()); err != nil || r.status != "pending" || r.code != "THROTTLED" || r.delay != time.Hour || r.sent != 1 {
		t.Fatal("retry-after lost")
	}
	r.item.Expires = time.Now().Add(-time.Minute)
	if _, err := s.Next(t.Context()); err != nil || r.status != "superseded" || r.code != "EXPIRED" || r.sent != 1 {
		t.Fatal("sent expired job")
	}
	s.Open = func(_, _ value.ID, _ []byte) (string, error) { return "", errors.New("unreadable") }
	if _, err := s.Next(t.Context()); err != nil || r.code != "TOKEN_UNAVAILABLE" || r.sent != 1 {
		t.Fatal("delivered unreadable token")
	}
}
