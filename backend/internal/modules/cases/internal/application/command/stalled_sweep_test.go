package command

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

type stalledSweepSignal struct {
	id   value.ID
	kind string
	due  time.Time
}
type stalledSweepFixture struct {
	rows                   []StalledCase
	selectionErr, writeErr error
	failAt                 int
	selects                []contract.StalledSweep
	writes                 []stalledSweepSignal
}

func (s *stalledSweepFixture) LockStalledCases(_ context.Context, p contract.StalledSweep) ([]StalledCase, error) {
	s.selects = append(s.selects, p)
	return s.rows, s.selectionErr
}
func (s *stalledSweepFixture) Signal(_ context.Context, id value.ID, kind string, due time.Time) error {
	s.writes = append(s.writes, stalledSweepSignal{id, kind, due})
	if len(s.writes) == s.failAt {
		return s.writeErr
	}
	return nil
}

func TestSweepStalledCases(t *testing.T) {
	id := func(b byte) value.ID { return value.ID{Valid: true, Bytes: [16]byte{b}} }
	now := time.Unix(100, 0)
	p := contract.StalledSweep{UrgentWindow: 19*time.Minute + 750*time.Microsecond, StandardWindow: 71 * time.Minute, Limit: 16}
	rows := []StalledCase{{ID: id(3), UpdatedAt: now, Urgency: "urgent"}, {ID: id(2), UpdatedAt: now.Add(time.Minute), Urgency: "standard"}, {ID: id(1), UpdatedAt: now.Add(2 * time.Minute), Urgency: "unknown"}}
	want := []stalledSweepSignal{{id(3), "stalled", now.Add(p.UrgentWindow)}, {id(2), "stalled", now.Add(time.Minute + p.StandardWindow)}, {id(1), "stalled", now.Add(2*time.Minute + p.StandardWindow)}}
	failed := errors.New("batch failed")
	for _, tt := range []struct {
		name           string
		selectionErr   error
		failAt, writes int
		wantErr        error
	}{{"ordered", nil, 0, 3, nil}, {"selection failure", failed, 0, 0, failed}, {"second signal failure", nil, 2, 2, failed}} {
		t.Run(tt.name, func(t *testing.T) {
			s := &stalledSweepFixture{rows: rows, selectionErr: tt.selectionErr, writeErr: failed, failAt: tt.failAt}
			if err := SweepStalledCases(t.Context(), s, p); err != tt.wantErr {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if !slices.Equal(s.selects, []contract.StalledSweep{p}) || !slices.Equal(s.writes, want[:tt.writes]) {
				t.Fatalf("selections=%v writes=%v", s.selects, s.writes)
			}
		})
	}
}
