package deletion_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

type memoryErasure struct {
	actor, receipt value.ID
	started        int
}

func (m *memoryErasure) StartAccount(_ context.Context, actor value.ID) (contract.Receipt, error) {
	if actor != m.actor {
		return contract.Receipt{}, contract.ErrNotDeletable
	}
	m.started++
	at := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	return contract.Receipt{ID: m.receipt, Status: "requested", RequestedAt: at,
		CleanupDueAt: at.Add(30 * 24 * time.Hour), ExceptionCodes: []string{}}, nil
}

func (*memoryErasure) StartCase(context.Context, value.ID, value.ID) error {
	return contract.ErrNotDeletable
}

func TestErasureRoutesWithoutDatabase(t *testing.T) {
	m := &memoryErasure{
		actor:   value.ParseID("11111111-1111-4111-8111-111111111111"),
		receipt: value.ParseID("22222222-2222-4222-8222-222222222222"),
	}
	challenge := value.ParseID("33333333-3333-4333-8333-333333333333")
	var starts, work int
	api := gin.New()
	deletion.Register(api.Group("/v1"), func(_ context.Context, in identity.Erasure, email, locale string) (identity.EmailChallenge, error) {
		if in.Mobile || email != "demo@example.invalid" || locale != "en" {
			return identity.EmailChallenge{}, identity.ErrInvalid
		}
		starts++
		return identity.EmailChallenge{ID: challenge.String()}, nil
	}, application.Confirmation{Work: func(ctx context.Context, run func(context.Context, identity.VerifyDeletion, contract.Erasure) error) error {
		work++
		return run(ctx, func(_ context.Context, in identity.Erasure, id value.ID, code string) (value.ID, error) {
			if in.Mobile || id != challenge || code != "000000" {
				return value.ID{}, identity.ErrChallenge
			}
			return m.actor, nil
		}, m)
	}})
	for _, tc := range []struct{ path, body, contains string }{
		{"/account-deletion/email/challenge", `{"email":"demo@example.invalid","locale":"en"}`, challenge.String()},
		{"/account-deletion/request", fmt.Sprintf(`{"challenge_id":%q,"code":"000000","confirm":true}`, challenge.String()), m.receipt.String()},
	} {
		req := httptest.NewRequest(http.MethodPost, "/v1"+tc.path, strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, req)
		if rec.Code != http.StatusAccepted || !strings.Contains(rec.Body.String(), tc.contains) ||
			rec.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatalf("driver-free Erasure route changed for %s: %d", tc.path, rec.Code)
		}
	}
	if starts != 1 || work != 1 || m.started != 1 {
		t.Fatal("Erasure did not use the typed proof and confirmation operations")
	}
}
