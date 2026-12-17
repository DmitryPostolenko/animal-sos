package command

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type publications struct {
	accountStore
	replay, draft *Receipt
	writes        []Publication
	count         int64
	denied        bool
}

func (s *publications) Creation(context.Context, ReceiptKey) (*Receipt, error) { return s.replay, nil }
func (s *publications) Draft(context.Context, value.ID, value.ID) (*Receipt, error) {
	return s.draft, nil
}

func (s *publications) Acceptances(context.Context, value.ID, string, string) (bool, error) {
	return !s.denied, nil
}

func (s *publications) RelatedVisible(context.Context, value.ID, value.ID) (bool, error) {
	return false, nil
}

func (s *publications) Publications(context.Context, value.ID, time.Time) (int64, time.Time, error) {
	return s.count, instant.Add(-30 * time.Minute), nil
}

func (s *publications) Publish(_ context.Context, p Publication) (value.ID, error) {
	s.writes = append(s.writes, p)
	s.draft = &Receipt{CaseID: caseID, Digest: p.Digest}
	return caseID, nil
}

func (s *publications) SaveCreation(_ context.Context, k ReceiptKey, r Receipt, expires time.Time) error {
	if k.Actor != actorID || !expires.Equal(instant.Add(24*time.Hour)) {
		return failure
	}
	s.replay = &r
	return nil
}

func TestPublication(t *testing.T) {
	s := new(publications)
	use := Publish{Work: work[PublicationStore](s), Digest: digest, Policy: Policy{ReportsEnabled: true, UGCRulesVersion: "v1"}}
	cmd := Create{ClientRequestID: actorID, Situation: "suspected_cruelty", ObservedAt: instant, UGCRulesVersion: "v1"}
	run := func(want error) {
		t.Helper()
		got, err := use.Execute(t.Context(), credentials, cmd, "key")
		if err != want || (want == nil && got.ID != caseID) || (want != nil && got.ID.Valid) {
			t.Fatalf("got %v, want %v", err, want)
		}
	}
	s.authErr = identity.ErrRequired
	run(identity.ErrRequired)
	s.authErr = nil
	s.denied = true
	run(contract.ErrDocumentsChanged)
	s.denied = false
	s.count = 5
	var limit *contract.Failure
	if _, err := use.Execute(t.Context(), credentials, cmd, "key"); !errors.As(err, &limit) || limit.Code != "RATE_LIMITED" || limit.RetryAfter != 1800 {
		t.Fatal("publication throttle")
	}
	s.count = 0
	cmd.RelatedCaseID = grantID
	run(contract.ErrNotFound)
	cmd.RelatedCaseID = value.ID{}
	run(nil)
	if len(s.writes) != 1 || s.writes[0].PublicPoint != nil || s.writes[0].EventVisibility != "participant" || s.writes[0].Visibility != "restricted" {
		t.Fatal("unsafe publication")
	}
	use.Policy.ReportsEnabled = false
	run(nil)
	s.viewErr = contract.ErrNotFound
	run(contract.ErrNotFound)
	s.viewErr = nil
	cmd.AnimalType = "dog"
	run(contract.ErrKeyReused)
	s.replay = nil
	run(contract.ErrDraftReused)
	cmd.AnimalType = ""
	run(nil)
	if len(s.writes) != 1 || s.views != 4 {
		t.Fatal("replay bypassed current view or repeated insert")
	}
}
