package messaging_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/messaging/infrastructure/cursor"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

type memoryHistory struct {
	actor, locked value.ID
	filter        query.Filter
}

func (h *memoryHistory) Account(context.Context, identity.Credentials) (value.ID, error) {
	return h.actor, nil
}

func (h *memoryHistory) LockRead(_ context.Context, id value.ID) error {
	h.locked = id
	return nil
}

func (h *memoryHistory) Grant(_ context.Context, id, actor value.ID) (application.Grant, error) {
	return application.Grant{Reporter: id == h.locked && actor == h.actor}, nil
}

func (h *memoryHistory) Messages(_ context.Context, filter query.Filter) ([]contract.Message, error) {
	h.filter = filter
	return nil, nil
}

func TestMessagingWithoutDatabase(t *testing.T) {
	id := value.ParseID("11111111-1111-4111-8111-111111111111")
	h := &memoryHistory{actor: value.ParseID("22222222-2222-4222-8222-222222222222")}
	key, staffKey := [32]byte{1}, [32]byte{2}
	var reads, writes int
	chat, err := messaging.New(messaging.Dependencies{
		Reads: func(ctx context.Context, run func(context.Context, query.Store) error) error {
			reads++
			return run(ctx, h)
		},
		Writes: func(context.Context, func(context.Context, command.Store) error) error {
			writes++
			return application.ErrBusy
		},
	}, true, key, staffKey)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	chat.Register(router.Group("/v1"))
	path := "/v1/cases/" + id.String() + "/messages"
	get := httptest.NewRecorder()
	router.ServeHTTP(get, httptest.NewRequest(http.MethodGet, path, nil))
	if get.Code != http.StatusOK || reads != 1 || writes != 0 || !h.filter.Reporter || h.filter.Staff || h.filter.Case != id || h.locked != id {
		t.Fatal("configured history did not use the participant work unit")
	}
	var page contract.Page
	if err := json.Unmarshal(get.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	checkCursor := func(k [32]byte, binding, raw string) {
		t.Helper()
		codec, err := cursor.New(k)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := codec.Decode("case-messages/after/"+binding, raw); err != nil {
			t.Fatal("cursor no longer matches the original audience and key")
		}
	}
	audience := domain.Participant{CaseID: id.String(), ActorID: h.actor.String(), Reporter: true}
	checkCursor(key, audience.Binding(), page.AfterCursor)
	staff, err := chat.StaffHistory(h)(t.Context(), "DEMO purpose", id, "", 10)
	if err != nil || !h.filter.Staff || h.filter.Reporter || h.filter.Case != id || reads != 1 {
		t.Fatal("staff history must use the supplied reader, not start mobile work")
	}
	checkCursor(staffKey, domain.StaffBinding(id.String(), "DEMO purpose"), staff.AfterCursor)

	const body = `{"assignment_id":"33333333-3333-4333-8333-333333333333","client_message_id":"44444444-4444-4444-8444-444444444444","plain_text":"DEMO"}`
	post := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	post.Header.Set("Content-Type", "application/json")
	post.Header.Set("Idempotency-Key", "DEMO-message-command")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, post)
	if rec.Code != http.StatusConflict || reads != 1 || writes != 1 || !strings.Contains(rec.Body.String(), "REQUEST_IN_PROGRESS") {
		t.Fatal("configured send did not use the separate write work unit")
	}
}
