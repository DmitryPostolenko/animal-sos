package staff

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
)

// Only QueryRow is available. The validation and write must use this same transaction.
type regionTx struct {
	pgx.Tx
	valid   bool
	err     error
	calls   []string
	checked string
	written *string
}

type scanFunc func(...any) error

func (f scanFunc) Scan(out ...any) error { return f(out...) }

func (tx *regionTx) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	switch {
	case strings.Contains(sql, "ST_IsValid"):
		tx.calls = append(tx.calls, "check")
		tx.checked = args[0].(string)
		return scanFunc(func(out ...any) error {
			*out[0].(*bool) = tx.valid
			return tx.err
		})
	case strings.Contains(sql, "INSERT INTO"):
		tx.calls = append(tx.calls, "insert")
		tx.written = args[1].(*string)
	case strings.Contains(sql, "UPDATE public.service_regions"):
		tx.calls = append(tx.calls, "update")
		tx.written = args[2].(*string)
	default:
		panic("unexpected region SQL")
	}
	return scanFunc(func(out ...any) error {
		*out[2].(*[]byte) = []byte(`{"type":"Polygon","coordinates":[]}`)
		return nil
	})
}

func TestRegionWriteTopology(t *testing.T) {
	polygon := contract.Polygon{{{Lat: 1, Lon: 2}, {Lat: 1, Lon: 3}, {Lat: 2, Lon: 2}, {Lat: 1, Lon: 2}}}
	outage := errors.New("validation unavailable")
	for _, test := range []struct {
		name                string
		update, omit, valid bool
		err, wantErr        error
		calls               []string
	}{
		{name: "invalid create", wantErr: contract.ErrInvalidRegionGeometry, calls: []string{"check"}},
		{name: "invalid replacement", update: true, wantErr: contract.ErrInvalidRegionGeometry, calls: []string{"check"}},
		{name: "validation outage", err: outage, wantErr: outage, calls: []string{"check"}},
		{name: "create", valid: true, calls: []string{"check", "insert"}},
		{name: "replace polygon", update: true, valid: true, calls: []string{"check", "update"}},
		{name: "omitted polygon", update: true, omit: true, calls: []string{"update"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			tx := &regionTx{valid: test.valid, err: test.err}
			save := Bind(tx).CreateRegion
			change := contract.RegionChange{Polygon: &polygon}
			if test.update {
				change.ID = value.ID{Valid: true}
				save = Bind(tx).UpdateRegion
			}
			if test.omit {
				change.Polygon = nil
			}
			_, err := save(t.Context(), change)
			if !errors.Is(err, test.wantErr) || !slices.Equal(tx.calls, test.calls) {
				t.Fatalf("calls %v, error %v", tx.calls, err)
			}
			if test.omit && tx.written != nil {
				t.Fatal("omitted boundary must remain SQL NULL")
			}
			if test.valid && (tx.checked == "" || tx.written == nil || *tx.written != tx.checked) {
				t.Fatal("write did not use the checked boundary")
			}
		})
	}
}
