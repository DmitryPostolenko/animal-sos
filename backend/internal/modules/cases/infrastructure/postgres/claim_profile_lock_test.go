package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
)

type claimFixtureTx struct{ pgx.Tx }

func TestAssignmentStoreJoinsOwnerLockToItsOwnTransaction(t *testing.T) {
	tx := &claimFixtureTx{}
	responder := value.ID{Bytes: [16]byte{13, 7}, Valid: true}
	failure := errors.New("fixture lock failure")
	calls := 0
	s := assignmentStore{Store: Store{tx: tx}, profileLock: func(ctx context.Context, gotTx pgx.Tx, gotResponder value.ID) error {
		calls++
		if ctx != t.Context() || gotTx != tx || gotResponder != responder {
			t.Fatal("the profile owner must receive the assignment's work transaction, context and responder")
		}
		return failure
	}}
	if err := s.LockProfile(t.Context(), responder); err != failure || calls != 1 {
		t.Fatalf("assignment returned %v after %d owner calls; want %v after one call", err, calls, failure)
	}
}
