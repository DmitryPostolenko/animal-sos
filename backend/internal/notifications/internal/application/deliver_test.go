package application

import (
	"context"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/notifications/internal/domain"
	"testing"
	"time"
)

type recordingProvider struct{ calls int }

func (p *recordingProvider) Send(context.Context, string, domain.PushMessage) domain.PushResult {
	p.calls++
	return domain.PushResult{Code: "RECORDED"}
}
func TestDeliverStopsBeforeCallingProvider(t *testing.T) {
	p := new(recordingProvider)
	msg := domain.PushMessage{ExpiresAt: time.Now().Add(-time.Minute)}
	if Deliver(t.Context(), p, msg, "", nil).Code != "EXPIRED" {
		t.Error("expired job eligible")
	}
	msg.ExpiresAt = time.Now().Add(time.Minute)
	if Deliver(t.Context(), p, msg, "", context.Canceled).Code != "TOKEN_UNAVAILABLE" || p.calls != 0 {
		t.Error("sent without a target")
	}
	if Deliver(t.Context(), p, msg, "synthetic", nil).Code != "RECORDED" || p.calls != 1 {
		t.Error("eligible job was not delivered exactly once")
	}
}
