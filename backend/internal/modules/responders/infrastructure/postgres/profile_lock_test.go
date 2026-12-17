package postgres

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type profileLockTx struct {
	pgx.Tx
	t     *testing.T
	actor value.ID
	err   error
	calls int
}

func (tx *profileLockTx) QueryRow(ctx context.Context, query string, args ...any) pgx.Row {
	tx.t.Helper()
	tx.calls++
	if ctx != tx.t.Context() || len(args) != 1 || args[0] != pgtype.UUID(tx.actor) {
		tx.t.Fatalf("profile lock did not receive original context and responder")
	}
	if !strings.Contains(query, "FROM public.responder_profiles") || !strings.Contains(query, "FOR UPDATE") {
		tx.t.Fatal("profile row must be locked in the caller's transaction")
	}
	return profileLockRow{tx.err}
}

type profileLockRow struct{ err error }

func (r profileLockRow) Scan(...any) error { return r.err }

func TestLockForCaseClaimUsesExistingTransactionAndAbsenceSemantics(t *testing.T) {
	dbFailure := errors.New("fixture database unavailable")
	for _, tc := range []struct {
		name string
		row  error
		want error
	}{
		{"found", nil, nil},
		{"missing", pgx.ErrNoRows, nil},
		{"database failure", dbFailure, dbFailure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			actor := value.ID{Bytes: [16]byte{13, 7}, Valid: true}
			tx := &profileLockTx{t: t, actor: actor, err: tc.row}
			if err := LockForCaseClaim(t.Context(), tx, actor); err != tc.want || tx.calls != 1 {
				t.Fatalf("profile lock returned %v after %d calls; want %v after one call", err, tx.calls, tc.want)
			}
		})
	}
}
