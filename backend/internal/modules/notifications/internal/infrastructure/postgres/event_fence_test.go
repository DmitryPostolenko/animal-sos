package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	casecontract "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/notifications/internal/application/job"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
)

type caseJobReadProbe struct {
	casecontract.OutboxDeliveryOperations
	request casecontract.CaseJobFence
	event   casecontract.CaseJobEvent
	found   bool
	err     error
	calls   int
}

func (s *caseJobReadProbe) ReadFencedCaseJob(_ context.Context, p casecontract.CaseJobFence) (casecontract.CaseJobEvent, bool, error) {
	s.request = p
	s.calls++
	return s.event, s.found, s.err
}

type unexpectedEventQuery struct{ sqlc.DBTX }

type unexpectedEventQueryRow struct{}

func (unexpectedEventQuery) QueryRow(context.Context, string, ...any) pgx.Row {
	return unexpectedEventQueryRow{}
}
func (unexpectedEventQueryRow) Scan(...any) error {
	return errors.New("legacy notification adapter queried the event")
}

func TestDeliveryEventUsesCaseFence(t *testing.T) {
	techErr := errors.New("synthetic case read failure")
	lease := job.Lease{
		ID:         value.ID{Valid: true, Bytes: [16]byte{1}},
		EventID:    value.ID{Valid: true, Bytes: [16]byte{2}},
		LeaseToken: value.ID{Valid: true, Bytes: [16]byte{3}},
	}
	at := time.Unix(100, 0)
	due := at.Add(time.Minute)
	wantEvent := casecontract.CaseJobEvent{
		Kind: "evaluate_case_response", EventType: "location_changed", Urgency: "urgent",
		CaseID: value.ID{Valid: true, Bytes: [16]byte{4}}, SourceAt: at, DueAt: &due,
		DispatchGeneration: 5, CurrentDispatch: true, Evaluated: true, ResponseSignaled: true,
	}
	for _, tc := range []struct {
		name         string
		event        casecontract.CaseJobEvent
		found        bool
		err, wantErr error
	}{
		{"read preserves fenced metadata", wantEvent, true, nil, nil},
		{"miss maps to lease lost", casecontract.CaseJobEvent{}, false, nil, job.ErrLeaseLost},
		{"technical error is not suppressed", casecontract.CaseJobEvent{}, false, techErr, techErr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			probe := &caseJobReadProbe{event: tc.event, found: tc.found, err: tc.err}
			reader := Delivery{OutboxDeliveryOperations: probe, q: sqlc.New(unexpectedEventQuery{})}
			got, err := reader.Event(t.Context(), lease)
			wantFence := casecontract.CaseJobFence{JobID: lease.ID, EventID: lease.EventID, LeaseToken: lease.LeaseToken}
			if probe.calls != 1 || probe.request != wantFence || got != tc.event || !errors.Is(err, tc.wantErr) {
				t.Fatalf("expected one Cases fenced read, exact metadata and preserved error: %v", err)
			}
		})
	}
}
