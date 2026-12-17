package postgres

import (
	"context"
	"crypto/sha256"
	"fmt"
	"reflect"
	"testing"

	media "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/wiring/postgres"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/erasuretracking"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

type trackCapture struct {
	pgx.Tx
	calls int
	sql   string
	args  []any
}

func (c *trackCapture) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	c.calls++
	c.sql, c.args = sql, args
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func TestTrackMediaExecIsExactlyTheOriginalStatement(t *testing.T) {
	const originalDigest = "dc585498b03c95bb91344d325cf4a57b195d353bfc437e581740d532629be5e6"
	job, target := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}, pgtype.UUID{Bytes: [16]byte{2}, Valid: true}
	for _, targets := range [][2]pgtype.UUID{{target, {}}, {{}, target}} {
		tx := &trackCapture{}
		tag, err := trackObjects(t.Context(), tx, job, targets[0], targets[1], media.ErasureCleanupTracking())
		if err != nil || tag.RowsAffected() != 1 || tx.calls != 1 ||
			!reflect.DeepEqual(tx.args, []any{job, targets[0], targets[1]}) ||
			fmt.Sprintf("%x", sha256.Sum256([]byte(tx.sql))) != originalDigest {
			t.Fatalf("tracking no longer executes the exact original SQL once with the original UUIDs: %d, %v", tx.calls, err)
		}
	}
	for _, invalid := range []erasuretracking.CleanupUpdate{{}, erasuretracking.NewCleanupUpdate("SELECT 1")} {
		tx := &trackCapture{}
		if _, err := trackObjects(t.Context(), tx, job, target, pgtype.UUID{}, invalid); err == nil || tx.calls != 0 {
			t.Fatal("missing or different Media SQL reached the transaction")
		}
	}
}
