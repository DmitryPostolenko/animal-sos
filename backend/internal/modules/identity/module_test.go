package identity_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/gin-gonic/gin"
)

type memoryProfile struct {
	want []byte
	at   time.Time
}

func (p memoryProfile) Profile(_ context.Context, digest []byte, at time.Time) (*application.Profile, error) {
	if !bytes.Equal(digest, p.want) || !at.Equal(p.at) {
		return nil, contract.ErrRequired
	}
	return &application.Profile{ID: "demo-account", Locale: "en", Status: "active", Roles: []string{"user"}}, nil
}

func TestIdentityWithoutDatabase(t *testing.T) {
	token := strings.Repeat("X", 44)
	at := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	module := identity.New(identity.Dependencies{Profile: query.Profile{
		Reader: memoryProfile{want: application.TokenDigest(token), at: at},
		Now:    func() time.Time { return at },
	}})
	router := gin.New()
	module.Register(router.Group("/v1"))
	request := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, request)
	const body = `{"id":"demo-account","display_name":null,"locale":"en","status":"active","roles":["user"],"usage_intent":null,"has_responder_profile":false}`
	if rec.Code != http.StatusOK || rec.Body.String() != body || rec.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("portable Identity did not return the same profile contract")
	}
}
