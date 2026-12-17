package transport

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

type accessFixture struct {
	mediaFixture
	stream  bool
	granted bool
}

func (f *accessFixture) Resolve(context.Context, value.ID, value.ID) (application.Derivative, error) {
	return application.Derivative{State: "ready", Processed: "processed/demo", Stream: f.stream}, nil
}

func (f *accessFixture) Grant(_ context.Context, grant command.Grant) (bool, error) {
	f.granted = grant.ID == f.id && grant.Family == f.id && grant.Rendition == "processed"
	return f.granted, nil
}

// The wire format is checked independently of the command result and HTTP DTO.
func TestMediaAccessWire(t *testing.T) {
	const id = "11111111-1111-4111-8111-111111111111"
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, tc := range []struct {
		name   string
		stream bool
		want   string
	}{
		{"signed", false, `{"kind":"signed_get","get_url":"https://demo.invalid/download/photo","expires_at":"2026-01-02T03:05:05Z","content_type":"image/jpeg"}`},
		{"stream", true, `{"kind":"authorized_stream","expires_at":"2026-01-02T03:05:05Z","content_type":"image/jpeg","stream_path":"/api/v1/media/11111111-1111-4111-8111-111111111111/stream"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := &accessFixture{mediaFixture: mediaFixture{id: value.ParseID(id)}, stream: tc.stream}
			signed := false
			h := Handler{Open: command.Open{
				Work: func(ctx context.Context, run func(context.Context, command.Grants) error) error {
					return run(ctx, fixture)
				},
				Now: func() time.Time { return now },
				Sign: func(_ context.Context, key string, expires time.Time) (string, error) {
					signed = key == "processed/demo" && expires.Equal(now.Add(time.Minute))
					return "https://demo.invalid/download/photo", nil
				},
			}}
			router := gin.New()
			h.Register(router.Group("/api/v1"))
			req := httptest.NewRequest(http.MethodPost, "/api/v1/media/"+id+"/access", strings.NewReader(`{"acknowledge_warning":false}`))
			req.Header.Set("Content-Type", "application/json")
			resp := httptest.NewRecorder()
			router.ServeHTTP(resp, req)
			if resp.Code != http.StatusOK || resp.Body.String() != tc.want || resp.Header().Get("Cache-Control") != "private, no-store" || signed == tc.stream || fixture.granted != tc.stream {
				t.Fatalf("unexpected access response: status=%d, signed=%t grant=%t", resp.Code, signed, fixture.granted)
			}
		})
	}
}
