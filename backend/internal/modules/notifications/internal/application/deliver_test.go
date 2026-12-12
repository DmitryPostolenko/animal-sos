package application

import (
	"context"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/domain"
)

func TestDeliverStopsBeforeCallingProvider(t *testing.T) {
	p := &PushProviderMock{SendFunc: func(context.Context, string, domain.PushMessage) domain.PushResult {
		return domain.PushResult{Code: "RECORDED"}
	}}
	msg := domain.PushMessage{ExpiresAt: time.Now().Add(-time.Minute)}
	if Deliver(t.Context(), p, msg, "", nil).Code != "EXPIRED" {
		t.Error("expired job eligible")
	}
	msg.ExpiresAt = time.Now().Add(time.Minute)
	if Deliver(t.Context(), p, msg, "", context.Canceled).Code != "TOKEN_UNAVAILABLE" || len(p.SendCalls()) != 0 {
		t.Error("sent without a target")
	}
	if Deliver(t.Context(), p, msg, "synthetic", nil).Code != "RECORDED" || len(p.SendCalls()) != 1 {
		t.Error("eligible job was not delivered exactly once")
	}
}
