package responders_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

type memoryProfile struct{ actor value.ID }

func (p memoryProfile) Account(_ context.Context, c identity.Credentials) (value.ID, error) {
	if !c.Supplied() {
		return value.ID{}, identity.ErrRequired
	}
	return p.actor, nil
}

func (memoryProfile) Profile(context.Context, value.ID) (*application.Profile, error) {
	return nil, nil
}

func TestProfileWithoutDatabase(t *testing.T) {
	id := value.ParseID("11111111-1111-4111-8111-111111111111")
	var reads, writes int
	module := responders.New(responders.Dependencies{
		Reads: func(ctx context.Context, run func(context.Context, application.Reader) error) error {
			reads++
			return run(ctx, memoryProfile{actor: id})
		},
		Writes: func(context.Context, func(context.Context, command.Store) error) error {
			writes++
			return application.ErrBusy
		},
	}, [32]byte{1})
	router := gin.New()
	module.Register(router.Group("/v1"))
	const path = "/v1/me/responder-profile"
	const token = "Bearer DEMO-synthetic-profile-route-token-no-privilege"
	request := httptest.NewRequest(http.MethodGet, path, nil)
	request.Header.Set("Authorization", token)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, request)
	want := fmt.Sprintf(`{"id":%q,"verification_status":"not_applied","display_name":null,"organization_name":null,"verification_contact":null,"region_id":null,"area_center":null,"radius_m":null,"animal_types":[],"requested_capabilities":[],"approved_capabilities":[],"availability":"paused","notification_preferences":{"new_case_push":false},"requested_area":null}`, id.String())
	if rec.Code != http.StatusOK || rec.Body.String() != want || rec.Header().Get("Cache-Control") != "private, no-store" || reads != 1 || writes != 0 {
		t.Fatalf("unexpected default profile: status %d, body %s", rec.Code, rec.Body)
	}
	request = httptest.NewRequest(http.MethodPatch, path, strings.NewReader(`{"notification_preferences":{"new_case_push":false}}`))
	request.Header.Set("Authorization", token)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", "DEMO-updating-profile")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, request)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "REQUEST_IN_PROGRESS") || reads != 1 || writes != 1 {
		t.Fatal("profile update did not use the configured write work unit")
	}
}
