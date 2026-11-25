package notifications

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

// PushMessage contains only fields approved for the provider; the device token
// is a separate target and is never retained by the recording transport.
type PushMessage struct {
	NotificationID, CaseID, Type, Locale string
	ExpiresAt                            time.Time
}

type PushResult struct {
	Code       string
	RetryAfter time.Duration
}

type PushProvider interface {
	Send(context.Context, string, PushMessage) PushResult
}

type RecordingPushProvider struct {
	mu       sync.Mutex
	messages []PushMessage
}

func (p *RecordingPushProvider) Send(_ context.Context, _ string, m PushMessage) PushResult {
	p.mu.Lock()
	defer p.mu.Unlock()
	const limit = 100
	if len(p.messages) == limit {
		copy(p.messages, p.messages[1:])
		p.messages = p.messages[:limit-1]
	}
	p.messages = append(p.messages, m)
	return PushResult{Code: "RECORDED"}
}

func (p *RecordingPushProvider) Messages() []PushMessage {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]PushMessage(nil), p.messages...)
}

type fcmProvider struct {
	endpoint string
	client   *http.Client
}

var projectIDPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{4,28}[a-z0-9]$`)

func NewPushProvider(ctx context.Context, mode, projectID string) (PushProvider, error) {
	switch mode {
	case "recording":
		return &RecordingPushProvider{}, nil
	case "fcm":
		if !projectIDPattern.MatchString(projectID) {
			return nil, errors.New("FCM project ID is required")
		}
		// Bound token refresh as well as the send. The reusable ADC source is
		// bound to worker lifetime so cancelling one attempt cannot poison it.
		stopRedirect := func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		ctx = context.WithValue(ctx, oauth2.HTTPClient, &http.Client{Timeout: 5 * time.Second, CheckRedirect: stopRedirect})
		source, err := google.DefaultTokenSource(ctx, "https://www.googleapis.com/auth/firebase.messaging")
		if err != nil {
			return nil, errors.New("FCM credentials unavailable")
		}
		client := oauth2.NewClient(ctx, source)
		client.Timeout = 10 * time.Second
		client.CheckRedirect = stopRedirect
		return &fcmProvider{"https://fcm.googleapis.com/v1/projects/" + projectID + "/messages:send", client}, nil
	default:
		return nil, errors.New("unknown push provider")
	}
}

func (p *fcmProvider) Send(ctx context.Context, token string, m PushMessage) PushResult {
	remaining := int64(time.Until(m.ExpiresAt) / time.Second)
	if remaining <= 0 {
		return PushResult{Code: "EXPIRED"}
	}
	body := "Open Animal SOS to view your notification."
	if strings.EqualFold(strings.SplitN(m.Locale, "-", 2)[0], "bg") {
		body = "Отворете Animal SOS, за да видите известието си."
	}
	data := map[string]string{"notification_id": m.NotificationID, "type": m.Type}
	if m.CaseID != "" {
		data["case_id"] = m.CaseID
	}
	payload, err := json.Marshal(map[string]any{"message": map[string]any{
		"token": token, "data": data,
		"notification": map[string]string{"title": "Animal SOS", "body": body},
		"android": map[string]any{"ttl": strconv.FormatInt(remaining, 10) + "s", "collapse_key": m.NotificationID,
			"notification": map[string]string{"tag": m.NotificationID}},
		"apns": map[string]any{"headers": map[string]string{"apns-expiration": strconv.FormatInt(m.ExpiresAt.Unix(), 10),
			"apns-collapse-id": m.NotificationID, "apns-push-type": "alert"}},
	}})
	if err != nil {
		return PushResult{Code: "PROVIDER_REJECTED"}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint, bytes.NewReader(payload))
	if err != nil {
		return PushResult{Code: "PROVIDER_REJECTED"}
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		return PushResult{Code: "TRANSIENT"}
	}
	defer resp.Body.Close()
	var result struct {
		Name  string
		Error struct {
			Details []struct {
				Type      string `json:"@type"`
				ErrorCode string
			}
		}
	}
	// Never persist or log a provider response, which can echo submitted data.
	decodeErr := json.NewDecoder(io.LimitReader(resp.Body, 32<<10)).Decode(&result)
	switch {
	case resp.StatusCode == http.StatusOK:
		if decodeErr == nil && result.Name != "" {
			return PushResult{Code: "ACCEPTED"}
		}
		return PushResult{Code: "TRANSIENT"}
	case resp.StatusCode == http.StatusNotFound && decodeErr == nil:
		for _, detail := range result.Error.Details {
			if detail.Type == "type.googleapis.com/google.firebase.fcm.v1.FcmError" && detail.ErrorCode == "UNREGISTERED" {
				return PushResult{Code: "UNREGISTERED"}
			}
		}
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return PushResult{Code: "PROVIDER_AUTH"}
	case resp.StatusCode == http.StatusTooManyRequests:
		return PushResult{Code: "THROTTLED", RetryAfter: max(time.Minute, retryAfter(resp.Header.Get("Retry-After"), time.Now()))}
	case resp.StatusCode >= 500 || resp.StatusCode == http.StatusRequestTimeout:
		return PushResult{Code: "TRANSIENT", RetryAfter: retryAfter(resp.Header.Get("Retry-After"), time.Now())}
	}
	return PushResult{Code: "PROVIDER_REJECTED"}
}

func retryAfter(header string, now time.Time) time.Duration {
	// Every local TTL is shorter than a month. If a provider asks for longer,
	// the job expires instead of making another request.
	const limit = 28 * 24 * time.Hour
	if seconds, err := strconv.ParseUint(header, 10, 64); err == nil {
		return time.Duration(min(seconds, uint64(limit/time.Second))) * time.Second
	}
	if date, err := http.ParseTime(header); err == nil {
		return min(limit, max(0, date.Sub(now)))
	}
	return 0
}
