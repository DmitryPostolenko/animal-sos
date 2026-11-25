package notifications

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
)

type pushRoundTrip func(*http.Request) (*http.Response, error)

func (f pushRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestFCMAlert(t *testing.T) {
	ctx := context.Background()
	expiry := time.Now().Add(3 * time.Minute)
	m := PushMessage{NotificationID: "DEMO-notice", CaseID: "DEMO-case", Type: "case_message_received", Locale: "bg-BG", ExpiresAt: expiry}
	call := pushRoundTrip(func(r *http.Request) (*http.Response, error) {
		var wire struct {
			Message struct {
				Token        string
				Data         map[string]string
				Notification map[string]string
				Android      struct {
					CollapseKey  string `json:"collapse_key"`
					TTL          string
					Notification map[string]string
				}
				APNS struct{ Headers map[string]string }
			}
		}
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if r.Method != "POST" || decoder.Decode(&wire) != nil {
			t.Fatal("unexpected FCM request")
		}
		got := wire.Message
		if got.Token != "DEMO-target" || !reflect.DeepEqual(got.Data, map[string]string{
			"notification_id": m.NotificationID, "case_id": m.CaseID, "type": m.Type,
		}) || !reflect.DeepEqual(got.Notification, map[string]string{"title": "Animal SOS", "body": "Отворете Animal SOS, за да видите известието си."}) {
			t.Error("wrong target, display text or navigation data")
		}
		ttl, err := time.ParseDuration(got.Android.TTL)
		if err != nil || ttl <= 0 || ttl > 3*time.Minute || got.Android.CollapseKey != m.NotificationID || got.Android.Notification["tag"] != m.NotificationID ||
			got.APNS.Headers["apns-expiration"] != strconv.FormatInt(expiry.Unix(), 10) || got.APNS.Headers["apns-collapse-id"] != m.NotificationID {
			t.Error("wrong expiry or collapse scope")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"name":"projects/DEMO/messages/1"}`))}, nil
	})
	provider := fcmProvider{"https://fcm.invalid/v1/projects/demo/messages:send", &http.Client{Transport: call}}
	if result := provider.Send(ctx, "DEMO-target", m); result.Code != "ACCEPTED" {
		t.Fatal("valid FCM response was not accepted")
	}
}

func TestFCMErrorClassification(t *testing.T) {
	const fcmError = `{"error":{"details":[{"@type":"type.googleapis.com/google.firebase.fcm.v1.FcmError","errorCode":"UNREGISTERED"}]}}`
	for _, tc := range []struct {
		status            int
		body, retry, want string
		delay             time.Duration
	}{
		{404, fcmError, "", "UNREGISTERED", 0},
		{404, `{"error":{"status":"NOT_FOUND"}}`, "", "PROVIDER_REJECTED", 0},
		{404, `{"error":{"details":[{"errorCode":"UNREGISTERED"}]}}`, "", "PROVIDER_REJECTED", 0},
		{400, fcmError, "", "PROVIDER_REJECTED", 0},
		{401, fcmError, "", "PROVIDER_AUTH", 0},
		{429, "", "12", "THROTTLED", time.Minute},
		{503, "", "121", "TRANSIENT", 121 * time.Second},
		{200, "{}", "", "TRANSIENT", 0},
	} {
		provider := fcmProvider{"https://fcm.invalid/send", &http.Client{Transport: pushRoundTrip(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: tc.status, Header: http.Header{"Retry-After": []string{tc.retry}}, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		})}}
		got := provider.Send(context.Background(), "DEMO-token", PushMessage{ExpiresAt: time.Now().Add(time.Minute)})
		if got.Code != tc.want || got.RetryAfter != tc.delay {
			t.Errorf("status %d: got %v, want %s with %v", tc.status, got, tc.want, tc.delay)
		}
	}
}

func TestPushRetryBudget(t *testing.T) {
	job := sqlc.ClaimNextPushJobRow{Attempts: 1}
	status, code, delay := pushOutcome(job, PushResult{Code: "THROTTLED", RetryAfter: 2 * time.Minute})
	if status != "pending" || code != "THROTTLED" || delay != 2*time.Minute {
		t.Fatal("throttled push ignored Retry-After")
	}
	job.Attempts = maxAttempts
	status, code, _ = pushOutcome(job, PushResult{Code: "TRANSIENT"})
	if status != "failed" || code != "TRANSIENT" {
		t.Fatal("final failure did not stop retries")
	}
	if _, code, _ := pushOutcome(job, PushResult{Code: "DEMO private external error"}); code != "PROVIDER_REJECTED" {
		t.Fatal("external error text escaped the safe code allowlist")
	}
}
