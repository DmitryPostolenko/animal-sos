package command

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type responderDecisionInboxFixture struct {
	got   contract.ResponderDecisionNotice
	calls int
	err   error
}

func (f *responderDecisionInboxFixture) InsertResponderDecision(_ context.Context, reviewID, recipientID value.ID, createdAt time.Time) error {
	f.got = contract.ResponderDecisionNotice{ReviewID: reviewID, ApplicantID: recipientID, ReviewedAt: createdAt}
	f.calls++
	return f.err
}

func TestRecordResponderDecision(t *testing.T) {
	p := contract.ResponderDecisionNotice{
		ReviewID:    value.ID{Valid: true, Bytes: [16]byte{1}},
		ApplicantID: value.ID{Valid: true, Bytes: [16]byte{2}},
		ReviewedAt:  time.Unix(1700000000, 123456000).UTC(),
	}
	for _, failure := range []error{nil, errors.New("test notice write failure")} {
		inbox := &responderDecisionInboxFixture{err: failure}
		if err := RecordResponderDecision(t.Context(), inbox, p); err != failure || inbox.got != p || inbox.calls != 1 {
			t.Fatalf("notice passed an unexpected payload or result: %+v (%d calls, err %v)", inbox.got, inbox.calls, err)
		}
	}
}
