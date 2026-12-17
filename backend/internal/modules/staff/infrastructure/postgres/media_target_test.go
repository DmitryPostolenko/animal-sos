package postgres

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
)

type mediaGrantTx struct{ pgx.Tx }

type mediaGrantReader func(context.Context, contract.StaffGrantTargetParams) (contract.StaffGrantTargetResult, error)

func (f mediaGrantReader) MediaTarget(ctx context.Context, input contract.StaffGrantTargetParams) (contract.StaffGrantTargetResult, error) {
	return f(ctx, input)
}

func TestMediaTargetUsesTheExistingStaffTransaction(t *testing.T) {
	tx, ctx := &mediaGrantTx{}, t.Context()
	id := value.ID{Valid: true, Bytes: [16]byte{1}}
	input := contract.StaffGrantTargetParams{ID: id, Rendition: "original", GlobalScope: true, Regions: []value.ID{id}, ExpiresAt: time.Unix(1600000000, 0)}
	result := contract.StaffGrantTargetResult{RegionID: id, ObjectKey: "synthetic-object", ContentType: "image/png", ByteLimit: 37, ExpiresAt: input.ExpiresAt}
	for _, targetErr := range []error{nil, value.ErrMissing, errors.New("synthetic adapter error")} {
		bound, calls := 0, 0
		store := Store{tx: tx, bind: Bindings{MediaGrantTarget: func(supplied pgx.Tx) contract.StaffGrantTargetReader {
			bound++
			if supplied != tx {
				t.Fatal("Media must get the current Staff transaction")
			}
			return mediaGrantReader(func(c context.Context, inputGot contract.StaffGrantTargetParams) (contract.StaffGrantTargetResult, error) {
				calls++
				if c != ctx || !reflect.DeepEqual(inputGot, input) {
					t.Fatalf("scope and target selection changed: %+v", inputGot)
				}
				return result, targetErr
			})
		}}}
		if got, err := store.MediaTarget(ctx, input); got != result || err != targetErr || bound != 1 || calls != 1 {
			t.Fatalf("Media result/error not preserved: %+v %v %d %d", got, err, bound, calls)
		}
	}
}
