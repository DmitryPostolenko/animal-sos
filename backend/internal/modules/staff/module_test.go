package staff_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

type memorySession struct {
	application.SessionsStore
	id     value.ID
	roles  []application.RoleScope
	expiry time.Time
	trace  []string
}

func (s *memorySession) SessionAccount(_ context.Context, digest []byte) (value.ID, error) {
	s.trace = append(s.trace, "account lookup")
	expected := sha256.Sum256([]byte(strings.Repeat("a", 43)))
	if !bytes.Equal(digest, expected[:]) {
		return value.ID{}, value.ErrMissing
	}
	return s.id, nil
}
func (s *memorySession) LockStaffAccount(context.Context, value.ID) (string, error) {
	s.trace = append(s.trace, "account lock")
	return "active", nil
}
func (s *memorySession) ActiveRoles(context.Context, value.ID) ([]application.RoleScope, error) {
	s.trace = append(s.trace, "roles")
	return s.roles, nil
}
func (s *memorySession) LockSession(context.Context, []byte, value.ID) (application.LockSessionResult, error) {
	s.trace = append(s.trace, "session lock")
	return application.LockSessionResult{ID: s.id, ExpiresAt: s.expiry}, nil
}

func TestStaffWithoutDatabase(t *testing.T) {
	const fixtureID = "11111111-1111-4111-8111-111111111111"
	region := value.ParseID("22222222-2222-4222-8222-222222222222")
	state := &memorySession{id: value.ParseID(fixtureID),
		roles:  []application.RoleScope{{Role: "moderator", RegionID: region}},
		expiry: time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC),
	}
	work := 0
	module, err := staff.New(staff.Work{Sessions: func(ctx context.Context, fn func(context.Context, application.SessionsStore) error) error {
		work++
		return fn(ctx, state)
	}}, staff.Config{Origin: "https://demo.invalid", Key: [32]byte{1}})
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	module.Register(router.Group("/api/v1"))
	get := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/me", nil)
		req.AddCookie(&http.Cookie{Name: "__Host-asos-staff-session", Value: strings.Repeat("a", 43)})
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, req)
		return resp
	}
	resp := get()
	var view struct {
		UserID string          `json:"user_id"`
		Roles  json.RawMessage `json:"roles"`
		CSRF   string          `json:"csrf_token"`
	}
	if resp.Code != 200 || json.Unmarshal(resp.Body.Bytes(), &view) != nil || view.UserID != fixtureID ||
		string(view.Roles) != `[{"role":"moderator","region_id":"22222222-2222-4222-8222-222222222222"}]` ||
		view.CSRF == "" || resp.Header().Get("Cache-Control") != "private, no-store" ||
		!slices.Equal(state.trace, []string{"account lookup", "account lock", "roles", "session lock"}) {
		t.Fatalf("scoped staff route: status=%d trace=%v", resp.Code, state.trace)
	}
	state.roles = nil
	state.trace = nil
	if denied := get(); denied.Code != 403 || work != 2 || !slices.Equal(state.trace, []string{"account lookup", "account lock", "roles"}) {
		t.Fatalf("changed role did not deny current session: status=%d trace=%v", denied.Code, state.trace)
	}
}
